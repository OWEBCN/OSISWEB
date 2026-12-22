package authz

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestGoPDFRendererRequiresExplicitUnicodeFont(t *testing.T) {
	renderer := GoPDFRenderer{}
	_, err := renderer.Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: time.Now().UTC(),
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
	})
	if !errors.Is(err, ErrDelegationPDFFontRequired) {
		t.Fatalf("expected explicit Unicode font requirement, got %v", err)
	}
}

func TestDelegationPDFTextSanitizationPreservesUnicodeAndRemovesControls(t *testing.T) {
	got := sanitizeDelegationPDFText("Ketua\u0000 OSIS — periode 2026/2027\u200f\nBendahara")
	if strings.ContainsRune(got, '\u0000') || strings.ContainsRune(got, '\u200f') {
		t.Fatal("control character was not removed")
	}
	if !strings.Contains(got, "Ketua") || !strings.Contains(got, "—") || !strings.Contains(got, "Bendahara") {
		t.Fatalf("Unicode text was not preserved: %q", got)
	}
	if strings.Contains(got, "\n") {
		t.Fatalf("line break should be normalized to a space: %q", got)
	}
}

func TestDelegationPDFRendererRejectsOversizedSourceBeforeRendering(t *testing.T) {
	item := DelegationHistoryItem{
		ID: "delegation-1",
		GrantorName: strings.Repeat("A", MaxDelegationPDFSourceBytes+1),
		StartsAt: time.Now().UTC(),
		CreatedAt: time.Now().UTC(),
	}
	renderer := GoPDFRenderer{FontData: []byte("font bytes are checked by renderer before this source limit")}
	_, err := renderer.Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: time.Now().UTC(),
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: []DelegationHistoryItem{item},
	})
	if err == nil || !strings.Contains(err.Error(), "bounded source size") {
		t.Fatalf("expected bounded source error, got %v", err)
	}
}


func TestDelegationPDFRendererRejectsOversizedFontBeforeParsing(t *testing.T) {
	renderer := GoPDFRenderer{FontData: make([]byte, MaxDelegationPDFFontBytes+1)}
	_, err := renderer.Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: time.Now().UTC(),
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
	})
	if err == nil || !strings.Contains(err.Error(), "bounded font size") {
		t.Fatalf("expected bounded font size error, got %v", err)
	}
}
