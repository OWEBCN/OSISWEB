package auditlog

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPMiddlewareAddsServerGeneratedRequestMetadata(t *testing.T) {
	var got Event
	handler := HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = EventFromContext(r.Context(), "test.request", OutcomeSuccess)
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.0.2.10:4321"
	req.Header.Set("User-Agent", "OWEB-test-agent")
	req.Header.Set(RequestIDHeader, "caller-controlled-id")
	req.Header.Set("X-Forwarded-For", "198.51.100.99")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	requestID := recorder.Header().Get(RequestIDHeader)
	if requestID == "" || requestID == "caller-controlled-id" {
		t.Fatalf("expected a server-generated request ID, got %q", requestID)
	}
	if len(requestID) != 36 || strings.Count(requestID, "-") != 4 {
		t.Fatalf("request ID is not UUID-shaped: %q", requestID)
	}
	if got.RequestID != requestID {
		t.Fatalf("event request ID = %q, response header = %q", got.RequestID, requestID)
	}
	if got.IPAddress != "192.0.2.10" {
		t.Fatalf("event IP address = %q, want remote peer IP", got.IPAddress)
	}
	if got.UserAgent != "OWEB-test-agent" {
		t.Fatalf("event user agent = %q", got.UserAgent)
	}
	if got.ActorType != ActorAnonymous || got.ActorUserID != "" {
		t.Fatalf("unauthenticated request actor = %#v, want anonymous", got)
	}
}

func TestEventFromContextUsesVerifiedActor(t *testing.T) {
	ctx := WithActor(t.Context(), Actor{
		UserID: "11111111-1111-4111-8111-111111111111",
		Type:   ActorUser,
		Label:  "Ketua",
	})
	event := EventFromContext(ctx, "proposal.approved", OutcomeSuccess)

	if event.ActorType != ActorUser || event.ActorUserID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("event actor = %#v", event)
	}
	if event.ActorLabel != "Ketua" {
		t.Fatalf("event actor label = %q, want Ketua", event.ActorLabel)
	}
}

func TestHTTPMiddlewareDoesNotFailOnInvalidRemoteAddress(t *testing.T) {
	var got Event
	handler := HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = EventFromContext(r.Context(), "test.request", OutcomeSuccess)
	}))
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "not-an-ip"
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if got.IPAddress != "" {
		t.Fatalf("invalid remote address should be omitted, got %q", got.IPAddress)
	}
}
