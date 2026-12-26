package operations

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestBuildCashbookReportXLSXUsesInlineTextAndPreservesExactAmounts(t *testing.T) {
	report := cashbookExportPayload{
		PeriodID: "period-test",
		Totals: []cashbookExportTotal{{Currency: "XTS", Direction: "in", Count: 2, Amount: "18446744073709551614"}},
		Breakdown: []cashbookExportBreakdown{{Account: "=HYPERLINK(\"https://invalid\")", Category: "donation & support", Currency: "XTS", Direction: "in", Count: 2, Amount: "18446744073709551614"}},
		Monthly: []cashbookExportMonthly{{Month: "2026-12", Currency: "XTS", Direction: "in", Count: 2, Amount: "18446744073709551614"}},
		Balances: []cashbookExportBalance{{Account: "vault", Currency: "XTS", Count: 2, Balance: "18446744073709551614"}},
	}
	data, err := buildCashbookReportXLSX(report)
	if err != nil { t.Fatalf("build XLSX: %v", err) }
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil { t.Fatalf("open XLSX: %v", err) }
	if len(reader.File) != 8 { t.Fatalf("archive entries=%d, want 8", len(reader.File)) }
	var workbook, sheet, balanceSheet string
	for _, file := range reader.File {
		rc, err := file.Open(); if err != nil { t.Fatal(err) }
		body, err := io.ReadAll(rc); _ = rc.Close(); if err != nil { t.Fatal(err) }
		switch file.Name {
		case "xl/workbook.xml": workbook = string(body)
		case "xl/worksheets/sheet2.xml": sheet = string(body)
		case "xl/worksheets/sheet4.xml": balanceSheet = string(body)
		}
	}
	if !strings.Contains(workbook, `name="Ringkasan"`) || !strings.Contains(workbook, `name="AkunKategori"`) || !strings.Contains(workbook, `name="Bulanan"`) || !strings.Contains(workbook, `name="SaldoAkun"`) {
		t.Fatalf("workbook sheet declarations missing: %s", workbook)
	}
	if !strings.Contains(sheet, "18446744073709551614") || !strings.Contains(sheet, "donation &amp; support") {
		t.Fatalf("worksheet lost exact text values: %s", sheet)
	}
	if !strings.Contains(sheet, `t="inlineStr"`) || !strings.Contains(sheet, "=HYPERLINK(") || strings.Contains(sheet, "<f>") {
		t.Fatalf("untrusted cell was not emitted as inert inline text: %s", sheet)
	}
	if !strings.Contains(balanceSheet, "vault") || !strings.Contains(balanceSheet, "XTS") || !strings.Contains(balanceSheet, "18446744073709551614") {
		t.Fatalf("account balance sheet lost exact balance values: %s", balanceSheet)
	}
}

func TestXLSXColumnName(t *testing.T) {
	cases := map[int]string{1:"A",26:"Z",27:"AA",52:"AZ",53:"BA",702:"ZZ",703:"AAA"}
	for input, want := range cases {
		if got := xlsxColumnName(input); got != want { t.Errorf("xlsxColumnName(%d)=%q, want %q", input, got, want) }
	}
}
