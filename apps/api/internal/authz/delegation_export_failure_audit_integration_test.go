package authz

import (
	"context"
	"errors"
	"testing"
)

func TestDelegationExportFailureAuditsPersistInPostgreSQL(t *testing.T) {
	tests := []struct {
		name string
		requestID string
		historyErr error
		renderErr error
	}{
		{
			name: "history query failure",
			requestID: "delegation-export-history-failure",
			historyErr: errors.New("history query unavailable"),
		},
		{
			name: "PDF renderer failure",
			requestID: "delegation-export-render-failure",
			renderErr: errors.New("PDF renderer unavailable"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
			history := &fakeDelegationHistoryReader{
				page: DelegationHistoryPage{Items: []DelegationHistoryItem{}},
				err: tt.historyErr,
			}
			renderer := &fakeDelegationPDFRenderer{err: tt.renderErr}
			service, err := NewDelegationExportService(
				history,
				SQLDelegationExportAuditRecorder{DB: f.db},
				renderer,
			)
			if err != nil {
				t.Fatalf("NewDelegationExportService: %v", err)
			}

			_, exportErr := service.Export(context.Background(), executive.grantorID, DelegationHistoryFilter{
				GrantPeriodID: executive.periodID,
				Status: "all",
			}, tt.requestID)
			if exportErr == nil {
				t.Fatal("expected export failure")
			}

			var actorID, periodID, status, outcome, requestID string
			var resultCount int
			if err := f.db.QueryRowContext(context.Background(), `
				SELECT actor_user_id::text, grant_period_id::text, status_filter,
				       outcome, result_count, request_id
				FROM audit.delegation_export_events
				WHERE request_id=$1
			`, tt.requestID).Scan(&actorID, &periodID, &status, &outcome, &resultCount, &requestID); err != nil {
				t.Fatalf("read persisted failure audit: %v", err)
			}
			if actorID != executive.grantorID || periodID != executive.periodID ||
				status != "all" || outcome != "failure" || resultCount != 0 ||
				requestID != tt.requestID {
				t.Fatalf("unexpected failure audit: actor=%s period=%s status=%s outcome=%s count=%d request=%s",
					actorID, periodID, status, outcome, resultCount, requestID)
			}
		})
	}
}
