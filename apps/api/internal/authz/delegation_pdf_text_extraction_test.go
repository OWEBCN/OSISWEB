package authz

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	pdftext "github.com/giraffesyo/pdf"
)

func extractDelegationPDFTextStrict(t *testing.T, data []byte) string {
	t.Helper()

	document, err := pdftext.ExtractWithOptions(
		context.Background(),
		bytes.NewReader(data),
		int64(len(data)),
		pdftext.Options{Strict: true, Concurrency: 1},
	)
	if err != nil {
		t.Fatalf("strict independent PDF text extraction failed: %v", err)
	}
	if len(document.Warnings) != 0 {
		t.Fatalf("strict PDF extraction returned warnings: %+v", document.Warnings)
	}
	if document.PageCount == 0 || document.PageCount != len(document.Pages) {
		t.Fatalf("PDF extraction page coverage mismatch: declared=%d extracted=%d", document.PageCount, len(document.Pages))
	}
	text := strings.Join(strings.Fields(document.Text()), " ")
	if text == "" {
		t.Fatal("independent PDF text extractor returned no text")
	}
	return text
}

func TestDefaultGoPDFRendererExtractsIndonesianUnicodeContent(t *testing.T) {
	now := time.Date(2026, time.December, 23, 3, 0, 0, 0, time.UTC)
	item := DelegationHistoryItem{
		ID: "00000000-0000-4000-8000-000000000044",
		GrantPeriodID: exportPeriodID,
		PeriodName: "2026/2027",
		GrantorName: "Ketua OSIS",
		DelegateName: "Wakil Ketua",
		PermissionCodes: []string{"proposal.approve.stage"},
		ScopeType: ScopeType("period"),
		ScopeLabel: "2026/2027",
		StartsAt: now,
		CreatedAt: now,
		Status: "active",
		Events: []DelegationHistoryEvent{{
			RevisionNumber: 1,
			EventType: "created",
			ActorName: "Ketua OSIS",
			OccurredAt: now,
			Reason: "Keuangan — pertanggungjawaban, proposal, dan verifikasi dokumen.",
		}},
	}
	data, err := NewDefaultGoPDFRenderer().Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: now,
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: []DelegationHistoryItem{item},
	})
	if err != nil {
		t.Fatalf("render Indonesian PDF: %v", err)
	}

	extracted := extractDelegationPDFTextStrict(t, data)
	for _, expected := range []string{
		"OWEB - RIWAYAT DELEGASI",
		"Ketua OSIS",
		"Wakil Ketua",
		"proposal.approve.stage",
		"Keuangan",
		"pertanggungjawaban",
		"verifikasi dokumen",
	} {
		if !strings.Contains(extracted, expected) {
			t.Errorf("extracted PDF text is missing %q; extracted text: %q", expected, extracted)
		}
	}
}

func TestDefaultGoPDFRendererExtractsEveryRecordAndEventAcrossPages(t *testing.T) {
	now := time.Date(2026, time.December, 23, 3, 0, 0, 0, time.UTC)
	items := make([]DelegationHistoryItem, 35)
	for i := range items {
		items[i] = DelegationHistoryItem{
			ID: fmt.Sprintf("00000000-0000-4000-8000-%012x", i+100),
			GrantPeriodID: exportPeriodID,
			PeriodName: "2026/2027",
			GrantorName: fmt.Sprintf("Grantor-%02d", i),
			DelegateName: fmt.Sprintf("Delegate-%02d", i),
			PermissionCodes: []string{"proposal.approve.stage"},
			ScopeType: ScopeType("period"),
			ScopeLabel: "2026/2027",
			StartsAt: now,
			CreatedAt: now,
			Status: "active",
			Events: []DelegationHistoryEvent{{
				RevisionNumber: 1,
				EventType: "created",
				ActorName: fmt.Sprintf("Actor-%02d", i),
				OccurredAt: now,
				Reason: fmt.Sprintf("Revision-reason-%02d — catatan lengkap.", i),
			}},
		}
	}
	data, err := NewDefaultGoPDFRenderer().Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: now,
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: items,
	})
	if err != nil {
		t.Fatalf("render multi-page delegation history: %v", err)
	}

	extracted := extractDelegationPDFTextStrict(t, data)
	for i := range items {
		for _, expected := range []string{
			fmt.Sprintf("Grantor-%02d", i),
			fmt.Sprintf("Delegate-%02d", i),
			fmt.Sprintf("Actor-%02d", i),
			fmt.Sprintf("Revision-reason-%02d", i),
		} {
			if !strings.Contains(extracted, expected) {
				t.Errorf("multi-page PDF text is missing %q", expected)
			}
		}
	}
}

func TestDefaultGoPDFRendererPreservesLongTextAndSanitizesFormattingControls(t *testing.T) {
	now := time.Date(2026, time.December, 23, 3, 0, 0, 0, time.UTC)
	longName := "Ketua OSIS — " + strings.Repeat("Nama-Panjang-", 90) + "AKHIR-NAMA"
	longReason := "Pertanggungjawaban — " + strings.Repeat("rincian-verifikasi-", 100) + "AKHIR-ALASAN"
	item := DelegationHistoryItem{
		ID: "00000000-0000-4000-8000-000000000077",
		GrantPeriodID: exportPeriodID,
		PeriodName: "2026/2027",
		GrantorName: longName + "\u200f",
		DelegateName: "Wakil\u200b Ketua",
		PermissionCodes: []string{"proposal.approve.stage"},
		ScopeType: ScopeType("period"),
		ScopeLabel: "2026/2027",
		StartsAt: now,
		CreatedAt: now,
		Status: "active",
		Events: []DelegationHistoryEvent{{
			RevisionNumber: 1,
			EventType: "created",
			ActorName: "Ketua OSIS",
			OccurredAt: now,
			Reason: longReason + "\u202e",
		}},
	}
	data, err := NewDefaultGoPDFRenderer().Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: now,
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: []DelegationHistoryItem{item},
	})
	if err != nil {
		t.Fatalf("render long-text delegation PDF: %v", err)
	}
	extracted := extractDelegationPDFTextStrict(t, data)
	for _, expected := range []string{"AKHIR-NAMA", "AKHIR-ALASAN", "Nama-Panjang-", "rincian-verifikasi-", "Wakil Ketua"} {
		if !strings.Contains(extracted, expected) {
			t.Errorf("extracted PDF text is missing %q", expected)
		}
	}
	for _, forbidden := range []string{"\u200f", "\u200b", "\u202e"} {
		if strings.Contains(extracted, forbidden) {
			t.Errorf("PDF retained invisible formatting character %U", []rune(forbidden)[0])
		}
	}
}

func TestDefaultGoPDFRendererAcceptsExactlyOneHundredRecords(t *testing.T) {
	now := time.Date(2026, time.December, 23, 3, 0, 0, 0, time.UTC)
	items := make([]DelegationHistoryItem, 100)
	for i := range items {
		items[i] = DelegationHistoryItem{
			ID: fmt.Sprintf("00000000-0000-4000-8000-%012x", i+500),
			GrantPeriodID: exportPeriodID,
			PeriodName: "2026/2027",
			GrantorName: fmt.Sprintf("Boundary-Grantor-%03d", i),
			DelegateName: fmt.Sprintf("Boundary-Delegate-%03d", i),
			PermissionCodes: []string{"proposal.approve.stage"},
			ScopeType: ScopeType("period"),
			ScopeLabel: "2026/2027",
			StartsAt: now,
			CreatedAt: now,
			Status: "active",
			Events: []DelegationHistoryEvent{{
				RevisionNumber: 1,
				EventType: "created",
				ActorName: fmt.Sprintf("Boundary-Actor-%03d", i),
				OccurredAt: now,
				Reason: fmt.Sprintf("Boundary-Reason-%03d", i),
			}},
		}
	}
	data, err := NewDefaultGoPDFRenderer().Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: now,
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: items,
	})
	if err != nil {
		t.Fatalf("render exactly 100 delegation records: %v", err)
	}
	extracted := extractDelegationPDFTextStrict(t, data)
	for _, expected := range []string{"Boundary-Grantor-000", "Boundary-Grantor-099", "Boundary-Delegate-099", "Boundary-Actor-099", "Boundary-Reason-099"} {
		if !strings.Contains(extracted, expected) {
			t.Errorf("100-record PDF is missing boundary marker %q", expected)
		}
	}
}
