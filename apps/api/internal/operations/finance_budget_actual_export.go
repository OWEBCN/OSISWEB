package operations

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

type budgetActualExportItem struct {
	Currency string `json:"currency_code"`
	Category string `json:"category_code"`
	Planned string `json:"planned_amount"`
	Actual string `json:"actual_amount"`
	Variance string `json:"variance_amount"`
	BudgetLines int64 `json:"budget_line_count"`
	Transactions int64 `json:"transaction_count"`
	HasBudget bool `json:"has_budget"`
	HasActual bool `json:"has_actual"`
}

type budgetActualExportPayload struct {
	PeriodID string `json:"period_id"`
	Matching string `json:"matching"`
	BudgetBasis string `json:"budget_basis"`
	ActualBasis string `json:"actual_basis"`
	Items []budgetActualExportItem `json:"items"`
}

func (h *Handler) exportBudgetActualReportXLSX(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	recorder := httptest.NewRecorder()
	h.getBudgetActualReport(recorder, r)
	if recorder.Code != http.StatusOK {
		writeOperationsError(w, recorder.Code)
		return
	}
	var report budgetActualExportPayload
	if err := json.Unmarshal(recorder.Body.Bytes(), &report); err != nil || report.PeriodID != scope.PeriodID {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	currency := strings.TrimSpace(r.URL.Query().Get("currency"))
	if currency == "" { currency = "all" }
	category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	coverage := strings.TrimSpace(r.URL.Query().Get("coverage"))
	if coverage == "" { coverage = "all" }
	if coverage != "all" && coverage != "budget" && coverage != "actual" && coverage != "both" {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	rows := [][]string{
		{"Budget vs Actual OWEB"},
		{"Periode", report.PeriodID},
		{"Basis budget", report.BudgetBasis},
		{"Basis aktual", report.ActualBasis},
		{"Pencocokan", report.Matching},
		{},
		{"Mata uang", "Kategori", "Anggaran", "Realisasi", "Selisih", "Jumlah baris anggaran", "Jumlah transaksi", "Ada anggaran", "Ada realisasi"},
	}
	for _, item := range report.Items {
		if currency != "all" && item.Currency != currency { continue }
		if category != "" && !strings.Contains(strings.ToLower(item.Category), category) { continue }
		if coverage == "budget" && !item.HasBudget || coverage == "actual" && !item.HasActual || coverage == "both" && (!item.HasBudget || !item.HasActual) { continue }
		rows = append(rows, []string{item.Currency,item.Category,item.Planned,item.Actual,item.Variance,fmt.Sprint(item.BudgetLines),fmt.Sprint(item.Transactions),fmt.Sprint(item.HasBudget),fmt.Sprint(item.HasActual)})
		if len(rows) > maxCashbookReportExportRows {
			writeOperationsError(w, http.StatusRequestEntityTooLarge)
			return
		}
	}
	workbook, err := buildFinanceReportSnapshotXLSX(rows)
	if err != nil { writeOperationsError(w, http.StatusServiceUnavailable); return }
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="laporan-budget-vs-actual.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(workbook)
}
