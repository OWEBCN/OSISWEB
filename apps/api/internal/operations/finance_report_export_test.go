package operations

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestFinanceReportSnapshotXLSXPreservesExactValuesAndInertCells(t *testing.T) {
	rows := [][]string{{"Jalur snapshot", "Nilai"}}
	flattenFinanceReportSnapshot(&rows, "", map[string]any{
		"amount": json.Number("9223372036854775807"),
		"formula": "=1+1",
		"label": "A&B <category>",
	})
	data, err := buildFinanceReportSnapshotXLSX(rows)
	if err != nil { t.Fatal(err) }
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil { t.Fatalf("open XLSX: %v", err) }
	var sheet string
	for _, file := range archive.File {
		if file.Name != "xl/worksheets/sheet1.xml" { continue }
		reader, err := file.Open(); if err != nil { t.Fatal(err) }
		content, err := io.ReadAll(reader); _ = reader.Close(); if err != nil { t.Fatal(err) }
		sheet = string(content)
	}
	for _, want := range []string{"9223372036854775807", "=1+1", "A&amp;B &lt;category&gt;", "t=\"inlineStr\""} {
		if !strings.Contains(sheet, want) { t.Fatalf("worksheet missing %q: %s", want, sheet) }
	}
	if strings.Contains(sheet, "<f>") { t.Fatalf("formula cell was emitted: %s", sheet) }
}
