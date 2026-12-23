package authz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestDelegationHistoryHTTPHidesRecordsFromNonParticipantsAndPreservesClosedPeriod(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()

	var outsiderID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, fmt.Sprintf("history_outsider_%d", time.Now().UnixNano())).Scan(&outsiderID); err != nil {
		t.Fatalf("create unrelated active user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = f.db.ExecContext(context.Background(),
			"UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", outsiderID)
	})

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
	export, err := NewDelegationExportService(history, SQLDelegationExportAuditRecorder{DB: f.db}, renderer)
	if err != nil {
		t.Fatalf("NewDelegationExportService: %v", err)
	}

	sessions := session.NewService(f.db)
	outsiderToken, err := sessions.Issue(ctx, outsiderID, "delegation-history-visibility-test")
	if err != nil {
		t.Fatalf("issue outsider session: %v", err)
	}
	grantorToken, err := sessions.Issue(ctx, executive.grantorID, "delegation-history-visibility-test")
	if err != nil {
		t.Fatalf("issue grantor session: %v", err)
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

	outsiderHistoryRequest := httptest.NewRequest(http.MethodGet, "/history?status=all", nil)
	outsiderHistoryRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: outsiderToken})
	outsiderHistoryResponse := httptest.NewRecorder()
	read.HistoryHandler().ServeHTTP(outsiderHistoryResponse, outsiderHistoryRequest)
	if outsiderHistoryResponse.Code != http.StatusOK {
		t.Fatalf("outsider history status=%d body=%s, want indistinguishable empty result", outsiderHistoryResponse.Code, outsiderHistoryResponse.Body.String())
	}
	var outsiderPage DelegationHistoryPage
	if err := json.Unmarshal(outsiderHistoryResponse.Body.Bytes(), &outsiderPage); err != nil {
		t.Fatalf("decode outsider history: %v", err)
	}
	if len(outsiderPage.Items) != 0 {
		t.Fatalf("nonparticipant received delegation history: %+v", outsiderPage.Items)
	}

	outsiderExportRequest := httptest.NewRequest(http.MethodGet,
		"/export?grant_period_id="+executive.periodID+"&status=all", nil)
	outsiderExportRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: outsiderToken})
	outsiderExportResponse := httptest.NewRecorder()
	read.ExportHandler().ServeHTTP(outsiderExportResponse, outsiderExportRequest)
	if outsiderExportResponse.Code != http.StatusOK {
		t.Fatalf("outsider export status=%d body=%s, want empty scoped export", outsiderExportResponse.Code, outsiderExportResponse.Body.String())
	}
	if len(renderer.document.Items) != 0 {
		t.Fatalf("nonparticipant export included delegation records: %+v", renderer.document.Items)
	}

	// Archiving the period must not erase the immutable history record. The
	// read/export projection derives period_closed from persisted period state.
	if _, err := f.db.ExecContext(ctx,
		"UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", executive.periodID); err != nil {
		t.Fatalf("archive test grant period: %v", err)
	}

	grantorHistoryRequest := httptest.NewRequest(http.MethodGet,
		"/history?grant_period_id="+executive.periodID+"&status=period_closed", nil)
	grantorHistoryRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: grantorToken})
	grantorHistoryResponse := httptest.NewRecorder()
	read.HistoryHandler().ServeHTTP(grantorHistoryResponse, grantorHistoryRequest)
	if grantorHistoryResponse.Code != http.StatusOK {
		t.Fatalf("closed-period history status=%d body=%s", grantorHistoryResponse.Code, grantorHistoryResponse.Body.String())
	}
	var closedPage DelegationHistoryPage
	if err := json.Unmarshal(grantorHistoryResponse.Body.Bytes(), &closedPage); err != nil {
		t.Fatalf("decode closed-period history: %v", err)
	}
	if len(closedPage.Items) != 1 || closedPage.Items[0].ID != executive.delegationID ||
		closedPage.Items[0].Status != "period_closed" {
		t.Fatalf("closed-period history must remain visible with derived status: %+v", closedPage.Items)
	}

	grantorExportRequest := httptest.NewRequest(http.MethodGet,
		"/export?grant_period_id="+executive.periodID+"&status=period_closed", nil)
	grantorExportRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: grantorToken})
	grantorExportResponse := httptest.NewRecorder()
	read.ExportHandler().ServeHTTP(grantorExportResponse, grantorExportRequest)
	if grantorExportResponse.Code != http.StatusOK {
		t.Fatalf("closed-period export status=%d body=%s", grantorExportResponse.Code, grantorExportResponse.Body.String())
	}
	if len(renderer.document.Items) != 1 ||
		renderer.document.Items[0].ID != executive.delegationID ||
		renderer.document.Items[0].Status != "period_closed" {
		t.Fatalf("closed-period export projection differs from history: %+v", renderer.document.Items)
	}
}
