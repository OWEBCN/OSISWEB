package authz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

type recordingDelegationReadAudit struct {
	event auditlog.Event
	err error
}

func (r *recordingDelegationReadAudit) Write(_ context.Context, event auditlog.Event) error {
	r.event = event
	return r.err
}

func TestDelegationReadDeniedAuditUsesVerifiedActorAndRequestMetadata(t *testing.T) {
	writer := &recordingDelegationReadAudit{}
	handler := &DelegationReadHTTPHandler{audit: writer}
	request := httptest.NewRequest("GET", "/delegations/export", nil)
	request.RemoteAddr = "192.0.2.10:4321"
	request.Header.Set("User-Agent", "OWEB-audit-test")
	response := httptest.NewRecorder()

	auditlog.HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := handler.recordDeniedAudit(r, "11111111-1111-4111-8111-111111111111", "authz.delegation_export.denied", "invalid_filter"); err != nil {
			t.Fatalf("recordDeniedAudit: %v", err)
		}
		w.WriteHeader(204)
	})).ServeHTTP(response, request)

	if writer.event.ActorType != auditlog.ActorUser || writer.event.ActorUserID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("audit actor = %#v", writer.event)
	}
	if writer.event.Action != "authz.delegation_export.denied" || writer.event.Outcome != auditlog.OutcomeDenied || writer.event.ReasonCode != "invalid_filter" {
		t.Fatalf("audit classification = %#v", writer.event)
	}
	if writer.event.RequestID == "" || writer.event.RequestID != response.Header().Get(auditlog.RequestIDHeader) {
		t.Fatalf("request ID was not sourced from middleware: %#v", writer.event)
	}
	if writer.event.IPAddress != "192.0.2.10" || writer.event.UserAgent != "OWEB-audit-test" {
		t.Fatalf("request metadata = %#v", writer.event)
	}
}

func TestDelegationReadDeniedAuditUsesAnonymousActorWithoutIdentity(t *testing.T) {
	writer := &recordingDelegationReadAudit{}
	handler := &DelegationReadHTTPHandler{audit: writer}
	request := httptest.NewRequest("GET", "/delegations/export", nil)
	auditlog.HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := handler.recordDeniedAudit(r, "", "authn.delegation_export.authentication_failed", "authentication_required"); err != nil {
			t.Fatalf("recordDeniedAudit: %v", err)
		}
	})).ServeHTTP(httptest.NewRecorder(), request)

	if writer.event.ActorType != auditlog.ActorAnonymous || writer.event.ActorUserID != "" {
		t.Fatalf("unauthenticated audit must not claim a user identity: %#v", writer.event)
	}
	if writer.event.Outcome != auditlog.OutcomeDenied || writer.event.ReasonCode != "authentication_required" {
		t.Fatalf("audit classification = %#v", writer.event)
	}
}

func TestDelegationReadDeniedAuditFailureIsPropagated(t *testing.T) {
	writer := &recordingDelegationReadAudit{err: errors.New("audit unavailable")}
	handler := &DelegationReadHTTPHandler{audit: writer}
	request := httptest.NewRequest("GET", "/delegations/export", nil)
	if err := handler.recordDeniedAudit(request, "", "authn.delegation_export.authentication_failed", "authentication_required"); err == nil {
		t.Fatal("audit failure must be propagated so the handler can fail closed")
	}
}
