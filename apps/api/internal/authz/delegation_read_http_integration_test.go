package authz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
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

	// Invalid-session denials are persisted as anonymous audit events. The
	// invalid cookie value is deliberately recognizable so the test can prove
	// that credentials are never copied into audit fields.
	missingToken := "do-not-log-this-session-token"
	missingRequest := httptest.NewRequest(http.MethodGet, "/history", nil)
	missingRequest.RemoteAddr = "192.0.2.10:4321"
	missingRequest.Header.Set("User-Agent", "delegation-audit-integration-test")
	missingRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: missingToken})
	missingSession := httptest.NewRecorder()
	auditlog.HTTPMiddleware(read.HistoryHandler()).ServeHTTP(missingSession, missingRequest)
	if missingSession.Code != http.StatusUnauthorized {
		t.Fatalf("missing-session history status=%d body=%s, want 401", missingSession.Code, missingSession.Body.String())
	}
	missingRequestID := missingSession.Header().Get(auditlog.RequestIDHeader)
	if missingRequestID == "" {
		t.Fatal("missing-session response did not expose server-generated request ID")
	}
	var anonymousActor, anonymousType, anonymousAction, anonymousOutcome, anonymousReason, anonymousRequestID, anonymousIP, anonymousUA string
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT COALESCE(actor_user_id::text, ''), actor_type, action, outcome, reason_code,
		       request_id, COALESCE(ip_address::text, ''), COALESCE(user_agent, '')
		FROM audit.events WHERE request_id=$1
	`, missingRequestID).Scan(&anonymousActor, &anonymousType, &anonymousAction, &anonymousOutcome,
		&anonymousReason, &anonymousRequestID, &anonymousIP, &anonymousUA); err != nil {
		t.Fatalf("read anonymous denial audit event: %v", err)
	}
	if anonymousActor != "" || anonymousType != "anonymous" ||
		anonymousAction != "authn.delegation_history.authentication_failed" ||
		anonymousOutcome != "denied" || anonymousReason != "authentication_required" ||
		anonymousRequestID != missingRequestID || anonymousIP != "192.0.2.10" ||
		anonymousUA != "delegation-audit-integration-test" {
		t.Fatalf("unexpected anonymous denial audit event: actor=%q type=%q action=%q outcome=%q reason=%q request=%q ip=%q ua=%q",
			anonymousActor, anonymousType, anonymousAction, anonymousOutcome, anonymousReason, anonymousRequestID, anonymousIP, anonymousUA)
	}
	if strings.Contains(strings.Join([]string{anonymousActor, anonymousType, anonymousAction, anonymousOutcome,
		anonymousReason, anonymousRequestID, anonymousIP, anonymousUA}, " "), missingToken) {
		t.Fatal("session token leaked into anonymous denial audit event")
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
			auditlog.HTTPMiddleware(read.HistoryHandler()).ServeHTTP(spoofResponse, spoofRequest)
			if spoofResponse.Code != http.StatusBadRequest {
				t.Fatalf("caller actor filter status=%d, want 400", spoofResponse.Code)
			}
			denialRequestID := spoofResponse.Header().Get(auditlog.RequestIDHeader)
			if denialRequestID == "" {
				t.Fatal("invalid-filter response did not expose server-generated request ID")
			}
			var denialActor, denialType, denialAction, denialOutcome, denialReason string
			if err := f.db.QueryRowContext(context.Background(), `
				SELECT COALESCE(actor_user_id::text, ''), actor_type, action, outcome, reason_code
				FROM audit.events WHERE request_id=$1
			`, denialRequestID).Scan(&denialActor, &denialType, &denialAction, &denialOutcome, &denialReason); err != nil {
				t.Fatalf("read authenticated denial audit event: %v", err)
			}
			if denialActor != actor.id || denialType != "user" ||
				denialAction != "authz.delegation_history.denied" ||
				denialOutcome != "denied" || denialReason != "invalid_filter" {
				t.Fatalf("unexpected authenticated denial audit event: actor=%q type=%q action=%q outcome=%q reason=%q",
					denialActor, denialType, denialAction, denialOutcome, denialReason)
			}

			invalidExportRequest := httptest.NewRequest(http.MethodGet, "/export?unknown_filter=1", nil)
			invalidExportRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: actor.token})
			invalidExportResponse := httptest.NewRecorder()
			auditlog.HTTPMiddleware(read.ExportHandler()).ServeHTTP(invalidExportResponse, invalidExportRequest)
			if invalidExportResponse.Code != http.StatusBadRequest {
				t.Fatalf("invalid export filter status=%d, want 400", invalidExportResponse.Code)
			}
			invalidExportRequestID := invalidExportResponse.Header().Get(auditlog.RequestIDHeader)
			var exportDenialActor, exportDenialType, exportDenialAction, exportDenialOutcome, exportDenialReason string
			if err := f.db.QueryRowContext(context.Background(), `
				SELECT COALESCE(actor_user_id::text, ''), actor_type, action, outcome, reason_code
				FROM audit.events WHERE request_id=$1
			`, invalidExportRequestID).Scan(&exportDenialActor, &exportDenialType, &exportDenialAction,
				&exportDenialOutcome, &exportDenialReason); err != nil {
				t.Fatalf("read invalid export denial audit event: %v", err)
			}
			if invalidExportRequestID == "" || exportDenialActor != actor.id || exportDenialType != "user" ||
				exportDenialAction != "authz.delegation_export.denied" ||
				exportDenialOutcome != "denied" || exportDenialReason != "invalid_filter" {
				t.Fatalf("unexpected export denial audit event: actor=%q type=%q action=%q outcome=%q reason=%q",
					exportDenialActor, exportDenialType, exportDenialAction, exportDenialOutcome, exportDenialReason)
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
				WHERE actor_user_id=$1::uuid AND grant_period_id=$2::uuid AND outcome='success'
				ORDER BY id DESC LIMIT 1
			`, actor.id, executive.periodID).Scan(&auditActor, &auditPeriod, &auditOutcome, &auditCount); err != nil {
				t.Fatalf("read export audit record: %v", err)
			}
			if auditActor != actor.id || auditPeriod != executive.periodID || auditOutcome != "success" || auditCount != len(page.Items) {
				t.Fatalf("export audit mismatch: actor=%s period=%s outcome=%s count=%d", auditActor, auditPeriod, auditOutcome, auditCount)
			}
		})
	}
}
