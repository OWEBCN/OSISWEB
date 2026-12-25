package operations

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

// exportFinanceReportVersionXLSX exports the immutable server-owned snapshot,
// not a newly computed report. JSON numbers are retained as json.Number and
// all worksheet cells are inert inline strings to preserve exact values.
func (h *Handler) exportFinanceReportVersionXLSX(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	scope, ok := authz.ScopeFromContext(r.Context())
	reportID := strings.TrimSpace(r.PathValue("reportID"))
	versionID := strings.TrimSpace(r.PathValue("versionID"))
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) ||
		!validOperationsUUID(reportID) || !validOperationsUUID(versionID) {
		writeOperationsError(w, http.StatusBadRequest)
		return
	}
	var raw []byte
	err := h.db.QueryRowContext(r.Context(), `
		SELECT v.report_data
		FROM finance.report_versions v
		INNER JOIN finance.reports r ON r.id=v.report_id AND r.period_id=v.period_id
		WHERE r.id=$1::uuid AND v.id=$2::uuid AND v.period_id=$3::uuid
	`, reportID, versionID, scope.PeriodID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var snapshot any
	if err := decoder.Decode(&snapshot); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows := [][]string{{"Jalur snapshot", "Nilai"}}
	flattenFinanceReportSnapshot(&rows, "", snapshot)
	if len(rows) > maxCashbookReportExportRows {
		writeOperationsError(w, http.StatusRequestEntityTooLarge)
		return
	}
	workbook, err := buildFinanceReportSnapshotXLSX(rows)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="laporan-keuangan-versi.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(workbook)
}

func flattenFinanceReportSnapshot(rows *[][]string, path string, value any) {
	if len(*rows) > maxCashbookReportExportRows { return }
	switch item := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(item))
		for key := range item { keys = append(keys, key) }
		// JSON object keys are sorted for deterministic workbook output.
		sort.Strings(keys)
		for _, key := range keys {
			next := key
			if path != "" { next = path + "." + key }
			flattenFinanceReportSnapshot(rows, next, item[key])
		}
	case []any:
		for index, child := range item {
			flattenFinanceReportSnapshot(rows, fmt.Sprintf("%s[%d]", path, index), child)
		}
	case nil:
		*rows = append(*rows, []string{path, ""})
	case string:
		*rows = append(*rows, []string{path, item})
	case json.Number:
		*rows = append(*rows, []string{path, item.String()})
	case bool:
		*rows = append(*rows, []string{path, fmt.Sprint(item)})
	default:
		*rows = append(*rows, []string{path, fmt.Sprint(item)})
	}
}

func buildFinanceReportSnapshotXLSX(rows [][]string) ([]byte, error) {
	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	if err := writeXLSXZipFile(archive, "[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`); err != nil { return nil, err }
	if err := writeXLSXZipFile(archive, "_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`); err != nil { return nil, err }
	if err := writeXLSXZipFile(archive, "xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Snapshot" sheetId="1" r:id="rId1"/></sheets></workbook>`); err != nil { return nil, err }
	if err := writeXLSXZipFile(archive, "xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`); err != nil { return nil, err }
	body, err := renderCashbookWorksheet(rows)
	if err != nil { return nil, err }
	if err := writeXLSXZipFile(archive, "xl/worksheets/sheet1.xml", body); err != nil { return nil, err }
	if err := archive.Close(); err != nil { return nil, err }
	return output.Bytes(), nil
}
