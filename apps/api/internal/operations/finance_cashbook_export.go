package operations

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

const maxCashbookReportExportRows = 10000

type cashbookExportTotal struct {
	Currency string `json:"currency_code"`
	Direction string `json:"direction"`
	Count int64 `json:"transaction_count"`
	Amount string `json:"amount"`
}
type cashbookExportBreakdown struct {
	Currency string `json:"currency_code"`
	Direction string `json:"direction"`
	Account string `json:"account_code"`
	Category string `json:"category_code"`
	Count int64 `json:"transaction_count"`
	Amount string `json:"amount"`
}
type cashbookExportMonthly struct {
	Month string `json:"month"`
	Currency string `json:"currency_code"`
	Direction string `json:"direction"`
	Count int64 `json:"transaction_count"`
	Amount string `json:"amount"`
}
type cashbookExportBalance struct {
	Currency string `json:"currency_code"`
	Account string `json:"account_code"`
	Balance string `json:"balance"`
	Count int64 `json:"transaction_count"`
}
type cashbookExportPayload struct {
	PeriodID string `json:"period_id"`
	From *string `json:"from"`
	To *string `json:"to"`
	Totals []cashbookExportTotal `json:"totals"`
	Breakdown []cashbookExportBreakdown `json:"by_account_category"`
	Balances []cashbookExportBalance `json:"balance_by_account_currency"`
	Monthly []cashbookExportMonthly `json:"by_month"`
}

// exportCashbookReportXLSX reuses the authorized, repeatable-read report query.
// All exported cells are inline strings: values are never interpreted as
// formulas and BIGINT aggregates remain exact even above JavaScript's range.
func (h *Handler) exportCashbookReportXLSX(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	recorder := httptest.NewRecorder()
	h.getCashbookReport(recorder, r)
	if recorder.Code != http.StatusOK {
		w.Header().Set("Content-Type", recorder.Header().Get("Content-Type"))
		writeOperationsJSON(w, recorder.Code, map[string]any{"error": strings.TrimSpace(recorder.Body.String())})
		return
	}
	var report cashbookExportPayload
	if err := json.Unmarshal(recorder.Body.Bytes(), &report); err != nil || report.PeriodID != scope.PeriodID {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	direction := strings.TrimSpace(r.URL.Query().Get("direction"))
	if direction == "" { direction = "all" }
	if direction != "all" && direction != "in" && direction != "out" {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	currency := strings.TrimSpace(r.URL.Query().Get("currency"))
	account := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("account")))
	if direction != "all" || currency != "" && currency != "all" || account != "" {
		filteredTotals := report.Totals[:0]
		for _, row := range report.Totals {
			if (direction == "all" || row.Direction == direction) && (currency == "" || currency == "all" || row.Currency == currency) {
				filteredTotals = append(filteredTotals, row)
			}
		}
		report.Totals = filteredTotals
		filteredBreakdown := report.Breakdown[:0]
		for _, row := range report.Breakdown {
			if (direction == "all" || row.Direction == direction) && (currency == "" || currency == "all" || row.Currency == currency) &&
				(account == "" || strings.Contains(strings.ToLower(row.Account+" "+row.Category), account)) {
				filteredBreakdown = append(filteredBreakdown, row)
			}
		}
		report.Breakdown = filteredBreakdown
		filteredMonthly := report.Monthly[:0]
		for _, row := range report.Monthly {
			if (direction == "all" || row.Direction == direction) && (currency == "" || currency == "all" || row.Currency == currency) {
				filteredMonthly = append(filteredMonthly, row)
			}
		}
		report.Monthly = filteredMonthly
		filteredBalances := report.Balances[:0]
		for _, row := range report.Balances {
			if (currency == "" || currency == "all" || row.Currency == currency) &&
				(account == "" || strings.Contains(strings.ToLower(row.Account), account)) {
				filteredBalances = append(filteredBalances, row)
			}
		}
		report.Balances = filteredBalances
	}
	data, err := buildCashbookReportXLSX(report)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="laporan-buku-kas.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func buildCashbookReportXLSX(report cashbookExportPayload) ([]byte, error) {
	if len(report.Totals)+len(report.Breakdown)+len(report.Balances)+len(report.Monthly) > maxCashbookReportExportRows {
		return nil, fmt.Errorf("cashbook report exceeds the %d-row XLSX export limit", maxCashbookReportExportRows)
	}
	sheets := []struct {
		name string
		rows [][]string
	}{
		{name: "Ringkasan", rows: [][]string{{"Mata uang", "Arah", "Transaksi", "Nominal"}, }},
		{name: "AkunKategori", rows: [][]string{{"Akun", "Kategori", "Mata uang", "Arah", "Transaksi", "Nominal"}}},
		{name: "Bulanan", rows: [][]string{{"Bulan UTC", "Mata uang", "Arah", "Transaksi", "Nominal"}}},
		{name: "SaldoAkun", rows: [][]string{{"Akun", "Mata uang", "Saldo bersih", "Transaksi"}}},
	}
	for _, item := range report.Totals {
		sheets[0].rows = append(sheets[0].rows, []string{item.Currency, item.Direction, fmt.Sprint(item.Count), item.Amount})
	}
	for _, item := range report.Breakdown {
		sheets[1].rows = append(sheets[1].rows, []string{item.Account, item.Category, item.Currency, item.Direction, fmt.Sprint(item.Count), item.Amount})
	}
	for _, item := range report.Monthly {
		sheets[2].rows = append(sheets[2].rows, []string{item.Month, item.Currency, item.Direction, fmt.Sprint(item.Count), item.Amount})
	}
	for _, item := range report.Balances {
		sheets[3].rows = append(sheets[3].rows, []string{item.Account, item.Currency, item.Balance, fmt.Sprint(item.Count)})
	}
	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	files := []struct{name, body string}{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/worksheets/sheet3.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/worksheets/sheet4.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Ringkasan" sheetId="1" r:id="rId1"/><sheet name="AkunKategori" sheetId="2" r:id="rId2"/><sheet name="Bulanan" sheetId="3" r:id="rId3"/><sheet name="SaldoAkun" sheetId="4" r:id="rId4"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/><Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet3.xml"/><Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet4.xml"/></Relationships>`},
	}
	for _, file := range files {
		if err := writeXLSXZipFile(archive, file.name, file.body); err != nil { return nil, err }
	}
	for index, sheet := range sheets {
		body, err := renderCashbookWorksheet(sheet.rows)
		if err != nil { return nil, err }
		if err := writeXLSXZipFile(archive, fmt.Sprintf("xl/worksheets/sheet%d.xml", index+1), body); err != nil { return nil, err }
	}
	if err := archive.Close(); err != nil { return nil, err }
	return output.Bytes(), nil
}

func writeXLSXZipFile(archive *zip.Writer, name, body string) error {
	writer, err := archive.Create(name)
	if err != nil { return err }
	_, err = writer.Write([]byte(body))
	return err
}

func renderCashbookWorksheet(rows [][]string) (string, error) {
	var body strings.Builder
	body.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for rowIndex, row := range rows {
		fmt.Fprintf(&body, "<row r=%q>", fmt.Sprint(rowIndex+1))
		for columnIndex, value := range row {
			var escaped bytes.Buffer
			if err := xml.EscapeText(&escaped, []byte(value)); err != nil { return "", err }
			fmt.Fprintf(&body, `<c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, xlsxColumnName(columnIndex+1), rowIndex+1, escaped.String())
		}
		body.WriteString("</row>")
	}
	body.WriteString("</sheetData></worksheet>")
	return body.String(), nil
}

func xlsxColumnName(index int) string {
	var result string
	for index > 0 {
		index--
		result = string(rune('A'+index%26)) + result
		index /= 26
	}
	return result
}
