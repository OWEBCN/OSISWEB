package authz

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestDelegationReadHTTPRejectsCallerControlledAuthorizationDimensions(t *testing.T) {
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
	export, err := NewDelegationExportService(history, SQLDelegationExportAuditRecorder{DB: f.db}, renderer)
	if err != nil {
		t.Fatalf("NewDelegationExportService: %v", err)
	}

	sessions := session.NewService(f.db)
	grantorToken, err := sessions.Issue(context.Background(), executive.grantorID, "delegation-query-boundary-test")
	if err != nil {
		t.Fatalf("issue grantor session: %v", err)
	}
	delegateToken, err := sessions.Issue(context.Background(), executive.delegateID, "delegation-query-boundary-test")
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

	// These dimensions are determined by immutable database state and the
	// authenticated session. A caller cannot select or widen them via query.
	forgedDimensions := []struct {
		name  string
		value string
	}{
		{name: "actor_user_id", value: "00000000-0000-4000-8000-000000000099"},
		{name: "grantor_user_id", value: "00000000-0000-4000-8000-000000000099"},
		{name: "delegate_user_id", value: "00000000-0000-4000-8000-000000000099"},
		{name: "role", value: "ketua"},
		{name: "position_code", value: executive.config.KetuaPositionCode},
		{name: "visibility", value: "all"},
		{name: "scope", value: "global"},
		{name: "scope_type", value: "global"},
		{name: "scope_id", value: executive.periodID},
		{name: "permission_code", value: "proposal.approve.stage"},
		{name: "permission_codes", value: "proposal.approve.stage"},
	}

	actors := []struct {
		name  string
		token string
	}{
		{name: "grantor", token: grantorToken},
		{name: "delegate", token: delegateToken},
	}

	for _, actor := range actors {
		t.Run(actor.name, func(t *testing.T) {
			for _, dimension := range forgedDimensions {
				t.Run(dimension.name+"/history", func(t *testing.T) {
					target := fmt.Sprintf("/history?grant_period_id=%s&status=all&%s=%s",
						executive.periodID, dimension.name, dimension.value)
					request := httptest.NewRequest(http.MethodGet, target, nil)
					request.AddCookie(&http.Cookie{Name: session.CookieName, Value: actor.token})
					response := httptest.NewRecorder()
					read.HistoryHandler().ServeHTTP(response, request)
					if response.Code != http.StatusBadRequest {
						t.Fatalf("forged %s history filter status=%d body=%s, want 400",
							dimension.name, response.Code, response.Body.String())
					}
				})
				t.Run(dimension.name+"/export", func(t *testing.T) {
					target := fmt.Sprintf("/export?grant_period_id=%s&status=all&%s=%s",
						executive.periodID, dimension.name, dimension.value)
					request := httptest.NewRequest(http.MethodGet, target, nil)
					request.AddCookie(&http.Cookie{Name: session.CookieName, Value: actor.token})
					response := httptest.NewRecorder()
					read.ExportHandler().ServeHTTP(response, request)
					if response.Code != http.StatusBadRequest {
						t.Fatalf("forged %s export filter status=%d body=%s, want 400",
							dimension.name, response.Code, response.Body.String())
					}
				})
			}
		})
	}
}
