package authz

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestWriteDelegationPDFVisualReviewFixture generates a deterministic synthetic
// multi-page PDF for human visual inspection when CI provides an output path.
func TestWriteDelegationPDFVisualReviewFixture(t *testing.T) {
	now := time.Date(2026, time.December, 23, 3, 0, 0, 0, time.UTC)
	items := make([]DelegationHistoryItem, 35)
	for i := range items {
		items[i] = DelegationHistoryItem{
			ID: fmt.Sprintf("00000000-0000-4000-8000-%012x", i+1),
			GrantPeriodID: exportPeriodID,
			PeriodName: "2026/2027",
			GrantorName: strings.Repeat("Ketua OSIS dan pengurus organisasi ", 3),
			DelegateName: strings.Repeat("Wakil Ketua bidang kegiatan ", 3),
			PermissionCodes: []string{"proposal.approve.stage", "finance.request.review"},
			ScopeType: ScopeType("period"),
			ScopeLabel: "Periode 2026/2027",
			StartsAt: now,
			CreatedAt: now,
			Status: "active",
			Events: []DelegationHistoryEvent{{
				RevisionNumber: 1,
				EventType: "created",
				ActorName: "Ketua OSIS",
				OccurredAt: now,
				Reason: "Keputusan delegasi — pertanggungjawaban, verifikasi dokumen, dan persetujuan kegiatan.",
			}},
		}
	}
	pdf, err := NewDefaultGoPDFRenderer().Render(context.Background(), DelegationPDFDocument{
		GeneratedAt: now,
		ActorUserID: exportActorID,
		Filter: DelegationHistoryFilter{GrantPeriodID: exportPeriodID, Status: "all"},
		Items: items,
	})
	if err != nil {
		t.Fatalf("render visual-review fixture: %v", err)
	}
	path := os.Getenv("OWEB_PDF_VISUAL_FIXTURE_PATH")
	if path == "" {
		t.Skip("visual-review artifact path is not configured")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture directory: %v", err)
	}
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		t.Fatalf("write visual-review fixture: %v", err)
	}
}
