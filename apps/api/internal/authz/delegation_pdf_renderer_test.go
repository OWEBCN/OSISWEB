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
		ID: "00000000-0000-4000-8000-000000000033",
		GrantPeriodID: exportPeriodID,
		Status: "active",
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

func TestGoPDFRendererRejectsOutOfScopeAndDuplicateItems(t *testing.T) {
	valid := DelegationHistoryItem{
		ID: "00000000-0000-4000-8000-000000000033",
		GrantPeriodID: exportPeriodID,
		Status: "active",
		StartsAt: time.Now().UTC(),
		CreatedAt: time.Now().UTC(),
	}
	cases := map[string][]DelegationHistoryItem{
		"cross-period": {{
			ID: valid.ID,
			GrantPeriodID: "00000000-0000-4000-8000-000000000044",
			Status: "active",
		}},
		"duplicate": {valid, valid},
		"unknown-status": {{
			ID: valid.ID,
			GrantPeriodID: exportPeriodID,
			Status: "unknown",
		}},
	}
	for name, items := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := (GoPDFRenderer{FontData: []byte("test font bytes")}).Render(context.Background(), DelegationPDFDocument{
				GeneratedAt: time.Now().UTC(),
				ActorUserID: exportActorID,
				Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
				Items: items,
			})
			if err == nil {
				t.Fatal("expected invalid PDF projection to be rejected")
			}
		})
	}
}

func TestGoPDFRendererRejectsExcessiveLifecycleEvents(t *testing.T) {
	item := DelegationHistoryItem{
		ID: "00000000-0000-4000-8000-000000000033",
		GrantPeriodID: exportPeriodID,
		Status: "active",
		StartsAt: time.Now().UTC(),
		CreatedAt: time.Now().UTC(),
		Events: make([]DelegationHistoryEvent, MaxDelegationPDFEvents+1),
	}
	_, err := (GoPDFRenderer{FontData: []byte("test font bytes")}).Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: time.Now().UTC(),
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: []DelegationHistoryItem{item},
	})
	if err == nil || !strings.Contains(err.Error(), "bounded event count") {
		t.Fatalf("expected bounded event count error, got %v", err)
	}
}


func TestGoPDFRendererRejectsMalformedFontBytes(t *testing.T) {
	_, err := (GoPDFRenderer{FontData: []byte("not-a-TrueType-font")}).Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: time.Now().UTC(),
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
	})
	if err == nil {
		t.Fatal("expected malformed font bytes to fail closed")
	}
}

func TestGoPDFRendererHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (NewDefaultGoPDFRenderer()).Render(ctx, DelegationPDFDocument{
		GeneratedAt: time.Now().UTC(),
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled context, got %v", err)
	}
}

func TestGoPDFRendererRejectsMoreThanOneHundredRecords(t *testing.T) {
	items := make([]DelegationHistoryItem, MaxDelegationPDFExportRecords+1)
	_, err := (GoPDFRenderer{FontData: []byte("font bytes are not parsed before record bounds")}).Render(
		context.Background(),
		DelegationPDFDocument{
			GeneratedAt: time.Now().UTC(),
			ActorUserID: exportActorID,
			Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
			Items: items,
		},
	)
	if !errors.Is(err, ErrDelegationExportTooManyRecords) {
		t.Fatalf("expected the 100-record export limit error, got %v", err)
	}
}

func TestValidateDelegationPDFOutputRejectsEmptyBytes(t *testing.T) {
	if _, err := validateDelegationPDFOutput(nil); err == nil {
		t.Fatal("expected empty PDF output to be rejected")
	}
}

func TestValidateDelegationPDFOutputAcceptsExactEightMiB(t *testing.T) {
	data := make([]byte, MaxDelegationPDFOutputBytes)
	got, err := validateDelegationPDFOutput(data)
	if err != nil {
		t.Fatalf("exact 8 MiB output should be accepted: %v", err)
	}
	if len(got) != MaxDelegationPDFOutputBytes {
		t.Fatalf("expected %d bytes, got %d", MaxDelegationPDFOutputBytes, len(got))
	}
}

func TestValidateDelegationPDFOutputRejectsAboveEightMiB(t *testing.T) {
	data := make([]byte, MaxDelegationPDFOutputBytes+1)
	if _, err := validateDelegationPDFOutput(data); err == nil {
		t.Fatal("expected output above 8 MiB to be rejected")
	}
}
