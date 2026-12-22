package authz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type delegationHTTPIntegrationPDFRenderer struct {
	document DelegationPDFDocument
}

func (r *delegationHTTPIntegrationPDFRenderer) Render(_ context.Context, document DelegationPDFDocument) ([]byte, error) {
	r.document = document
	return []byte("%PDF-1.7 integration fixture"), nil
}

func TestDelegationReadAndExportHTTPUseAuthenticatedSessionAndSameProjection(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)

	if _, err := f.db.ExecContext(context.Background(), `
		UPDATE access.permissions SET is_delegable=TRUE WHERE permission_code=$1
	`, DelegableProposalStageApproval); err != nil {
		t.Fatalf("enable approved delegation permission: %v", err)
	}

	authorization, err := NewServiceWithConfig(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewServiceWithConfig: %v", err)
	}
	delegations, err := NewDelegationService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}
	history, err := NewDelegationHistoryService(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewDelegationHistoryService: %v", err)
	}
	renderer := &delegationHTTPIntegrationPDFRenderer{}
	exportAudit := SQLDelegationExportAuditRecorder{DB: f.db}
	export, err := NewDelegationExportService(history, exportAudit, renderer)
	if err != nil {
		t.Fatalf("NewDelegationExportService: %v", err)
	}

	// Use the real PostgreSQL-backed session service, not a request-supplied
	// actor ID or a fake authenticator.
	sessions := session.NewService(f.db)
	grantorToken, err := sessions.Issue(context.Background(), executive.grantorID, "delegation-http-integration-test")
	if err != nil {
		t.Fatalf("issue grantor session: %v", err)
	}
	delegateToken, err := sessions.Issue(context.Background(), executive.delegateID, "delegation-http-integration-test")
	if err != nil {
		t.Fatalf("issue delegate session: %v", err)
	}

	identityOrigin := func(next http.Handler) http.Handler { return next }
	auth, err := NewDelegationHTTPHandler(f.db, delegations, sessions, identityOrigin)
	if err != nil {
		t.Fatalf("NewDelegationHTTPHandler: %v", err)
	}
	read, err := NewDelegationReadHTTPHandler(auth, history, export)
	if err != nil {
		t.Fatalf("NewDelegationReadHTTPHandler: %v", err)
	}

	// A missing session is rejected before any history is disclosed.
	missingSession := httptest.NewRecorder()
	read.HistoryHandler().ServeHTTP(missingSession, httptest.NewRequest(http.MethodGet, "/history", nil))
	if missingSession.Code != http.StatusUnauthorized {
		t.Fatalf("missing-session history status=%d body=%s, want 401", missingSession.Code, missingSession.Body.String())
	}

	// Both immutable participants can read the same single delegation, while
	// the actor identity comes only from each server-side session.
	for _, actor := range []struct {
		name  string
		token string
		id    string
	}{
		{name: "grantor", token: grantorToken, id: executive.grantorID},
		{name: "delegate", token: delegateToken, id: executive.delegateID},
	} {
		t.Run(actor.name, func(t *testing.T) {
			historyRequest := httptest.NewRequest(http.MethodGet, "/history?status=all", nil)
			historyRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: actor.token})
			historyResponse := httptest.NewRecorder()
			read.HistoryHandler().ServeHTTP(historyResponse, historyRequest)
			if historyResponse.Code != http.StatusOK {
				t.Fatalf("history status=%d body=%s, want 200", historyResponse.Code, historyResponse.Body.String())
			}
			if historyResponse.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("history cache policy=%q", historyResponse.Header().Get("Cache-Control"))
			}

			var page DelegationHistoryPage
			if err := json.Unmarshal(historyResponse.Body.Bytes(), &page); err != nil {
				t.Fatalf("decode history response: %v", err)
			}
			if len(page.Items) != 1 || page.Items[0].ID != executive.delegationID {
				t.Fatalf("unexpected history projection for %s: %+v", actor.name, page.Items)
			}

			// The endpoint rejects caller-selected actor/visibility fields.
			spoofRequest := httptest.NewRequest(http.MethodGet,
				"/history?actor_user_id=00000000-0000-4000-8000-000000000099", nil)
			spoofRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: actor.token})
			spoofResponse := httptest.NewRecorder()
			read.HistoryHandler().ServeHTTP(spoofResponse, spoofRequest)
			if spoofResponse.Code != http.StatusBadRequest {
				t.Fatalf("caller actor filter status=%d, want 400", spoofResponse.Code)
			}

			exportRequest := httptest.NewRequest(http.MethodGet,
				"/export?grant_period_id="+executive.periodID+"&status=all", nil)
			exportRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: actor.token})
			exportResponse := httptest.NewRecorder()
			read.ExportHandler().ServeHTTP(exportResponse, exportRequest)
			if exportResponse.Code != http.StatusOK {
				t.Fatalf("export status=%d body=%s, want 200", exportResponse.Code, exportResponse.Body.String())
			}
			if exportResponse.Header().Get("Content-Type") != "application/pdf" ||
				exportResponse.Header().Get("Cache-Control") != "private, no-store" ||
				exportResponse.Header().Get("X-Content-Type-Options") != "nosniff" ||
				!strings.Contains(exportResponse.Header().Get("Content-Disposition"), "attachment;") {
				t.Fatalf("unsafe or incomplete export headers: %#v", exportResponse.Header())
			}
			if !strings.HasPrefix(exportResponse.Body.String(), "%PDF-1.7") {
				t.Fatalf("unexpected export body: %q", exportResponse.Body.String())
			}
			if len(renderer.document.Items) != len(page.Items) ||
				len(renderer.document.Items) != 1 ||
				renderer.document.Items[0].ID != page.Items[0].ID {
				t.Fatalf("history/export projections differ: history=%+v export=%+v", page.Items, renderer.document.Items)
			}
			if renderer.document.ActorUserID != actor.id {
				t.Fatalf("renderer actor=%q, want session principal %q", renderer.document.ActorUserID, actor.id)
			}

			var auditActor, auditPeriod, auditOutcome string
			var auditCount int
			if err := f.db.QueryRowContext(context.Background(), `
				SELECT actor_user_id::text, grant_period_id::text, outcome, result_count
				FROM audit.delegation_export_events
				WHERE request_id = (
					SELECT request_id FROM audit.delegation_export_events
					WHERE actor_user_id=$1::uuid AND grant_period_id=$2::uuid
					ORDER BY created_at DESC LIMIT 1
				)
				ORDER BY created_at DESC LIMIT 1
			`, actor.id, executive.periodID).Scan(&auditActor, &auditPeriod, &auditOutcome, &auditCount); err != nil {
				t.Fatalf("read export audit record: %v", err)
			}
			if auditActor != actor.id || auditPeriod != executive.periodID || auditOutcome != "success" || auditCount != len(page.Items) {
				t.Fatalf("export audit mismatch: actor=%s period=%s outcome=%s count=%d", auditActor, auditPeriod, auditOutcome, auditCount)
			}
		})
	}
}
