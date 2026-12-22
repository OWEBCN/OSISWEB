package authz

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestDefaultGoPDFRendererEmbedsUnicodeFontAndRendersIndonesianPDF(t *testing.T) {
	renderer := NewDefaultGoPDFRenderer()
	if len(renderer.FontData) == 0 {
		t.Fatal("embedded Noto Sans font is empty")
	}

	now := time.Date(2026, time.December, 23, 3, 0, 0, 0, time.UTC)
	item := DelegationHistoryItem{
		ID: "00000000-0000-4000-8000-000000000033",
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
	pdf, err := renderer.Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: now,
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: []DelegationHistoryItem{item},
	})
	if err != nil {
		t.Fatalf("render Indonesian PDF: %v", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatal("renderer did not produce a complete PDF")
	}
	if len(pdf) < 1000 {
		t.Fatalf("PDF unexpectedly small: %d bytes", len(pdf))
	}
}

func TestDefaultGoPDFRendererPaginatesLongHistory(t *testing.T) {
	renderer := NewDefaultGoPDFRenderer()
	now := time.Date(2026, time.December, 23, 3, 0, 0, 0, time.UTC)
	items := make([]DelegationHistoryItem, 35)
	for i := range items {
		items[i] = DelegationHistoryItem{
			ID: strings.Replace(exportPeriodID, "00000000", strings.Repeat("0", 7)+string(rune('1'+i%9)), 1),
			GrantPeriodID: exportPeriodID,
			PeriodName: "2026/2027",
			GrantorName: strings.Repeat("Ketua OSIS dan pengurus organisasi ", 3),
			DelegateName: strings.Repeat("Wakil Ketua bidang kegiatan ", 3),
			PermissionCodes: []string{"proposal.approve.stage"},
			ScopeType: ScopeType("period"),
			ScopeLabel: "2026/2027",
			StartsAt: now,
			CreatedAt: now,
			Status: "active",
		}
	}
	// Use deterministic, valid, unique UUID-like identifiers.
	for i := range items {
		items[i].ID = "00000000-0000-4000-8000-00000000" + strings.ToLower(string([]byte{
			"0123456789abcdef"[i/16], "0123456789abcdef"[i%16],
		}))
	}
	pdf, err := renderer.Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: now,
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: items,
	})
	if err != nil {
		t.Fatalf("render multi-page history: %v", err)
	}
	// gopdf emits one /Type /Page entry per page plus one /Type /Pages tree.
	if count := bytes.Count(pdf, []byte("/Type /Page")); count < 3 {
		t.Fatalf("expected a multi-page PDF, found only %d page-tree/page markers", count)
	}
	if !bytes.HasSuffix(bytes.TrimSpace(pdf), []byte("%%EOF")) {
		t.Fatal("multi-page PDF is missing its EOF marker")
	}
}
