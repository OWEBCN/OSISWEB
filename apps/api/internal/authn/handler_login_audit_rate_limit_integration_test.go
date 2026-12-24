package authn

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
)

type authAuditRow struct {
	actorType   string
	actorUserID sql.NullString
	actorLabel  sql.NullString
	action      string
	entityType  sql.NullString
	entityID    sql.NullString
	outcome     string
	reasonCode  sql.NullString
	requestID   sql.NullString
	ipAddress   sql.NullString
	userAgent   sql.NullString
}

func sendLoginRequestWithMetadata(t *testing.T, handler http.Handler, ip, userAgent, username, plainPassword string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"username": username, "password": plainPassword})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(string(body)))
	request.RemoteAddr = ip + ":43210"
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set(auditlog.RequestIDHeader, "caller-supplied-request-id")
	request.Header.Set("X-Forwarded-For", "203.0.113.99")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func readAuthLoginAuditRows(t *testing.T, ctx context.Context, db *sql.DB, userAgent string) []authAuditRow {
	t.Helper()
	rows, err := db.QueryContext(ctx, `
		SELECT actor_type, actor_user_id::text, actor_label, action,
		       entity_type, entity_id::text, outcome, reason_code,
		       request_id, ip_address::text, user_agent
		FROM audit.events
		WHERE user_agent=$1 AND action IN ('auth.login.failed','auth.login.succeeded')
	`, userAgent)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var events []authAuditRow
	for rows.Next() {
		var event authAuditRow
		if err := rows.Scan(
			&event.actorType, &event.actorUserID, &event.actorLabel, &event.action,
			&event.entityType, &event.entityID, &event.outcome, &event.reasonCode,
			&event.requestID, &event.ipAddress, &event.userAgent,
		); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return events
}

func TestLoginHandlerRateLimitsAndAuditsAnonymousAttemptsWithoutCredentials(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	username := fmt.Sprintf("login_audit_%d", time.Now().UnixNano())
	plainPassword := "correct-password-for-audit-test"
	userID := createAuthTestUser(t, ctx, db, username, plainPassword)

	handler, _ := newTestHandler(t, db)
	handler.limiter = NewLoginLimiter(2, 15*time.Minute, 100)
	mux := http.NewServeMux()
	handler.Register(mux)
	wrapped := auditlog.HTTPMiddleware(mux)

	userAgent := fmt.Sprintf("oweb-login-audit-%d", time.Now().UnixNano())
	failureIP := "198.51.100.77"
	var failureRequestIDs []string
	var genericFailureBody string
	for attempt := 0; attempt < 2; attempt++ {
		response := sendLoginRequestWithMetadata(t, wrapped, failureIP, userAgent, username, "wrong-password")
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("invalid credential attempt %d status=%d body=%s, want 401", attempt+1, response.Code, response.Body.String())
		}
		if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Pragma") != "no-cache" {
			t.Fatalf("login failure response cache headers: Cache-Control=%q Pragma=%q",
				response.Header().Get("Cache-Control"), response.Header().Get("Pragma"))
		}
		if attempt == 0 {
			genericFailureBody = response.Body.String()
		} else if response.Body.String() != genericFailureBody {
			t.Fatalf("invalid credential response changed between attempts: first=%s second=%s",
				genericFailureBody, response.Body.String())
		}
		if strings.Contains(response.Body.String(), username) || strings.Contains(response.Body.String(), "wrong-password") {
			t.Fatalf("login failure response leaked credential material: %s", response.Body.String())
		}
		requestID := response.Header().Get(auditlog.RequestIDHeader)
		if requestID == "" || requestID == "caller-supplied-request-id" {
			t.Fatalf("login response did not replace caller request ID with a server ID: %q", requestID)
		}
		failureRequestIDs = append(failureRequestIDs, requestID)
	}

	limited := sendLoginRequestWithMetadata(t, wrapped, failureIP, userAgent, username, "wrong-password")
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("third login attempt status=%d body=%s, want 429", limited.Code, limited.Body.String())
	}
	if limited.Header().Get("Retry-After") != "900" {
		t.Fatalf("rate-limited Retry-After=%q, want 900 seconds", limited.Header().Get("Retry-After"))
	}
	if limited.Header().Get("Cache-Control") != "no-store" || limited.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("rate-limited response cache headers: Cache-Control=%q Pragma=%q",
			limited.Header().Get("Cache-Control"), limited.Header().Get("Pragma"))
	}
	limitedRequestID := limited.Header().Get(auditlog.RequestIDHeader)
	if limitedRequestID == "" || limitedRequestID == "caller-supplied-request-id" {
		t.Fatalf("rate-limited response did not use a server request ID: %q", limitedRequestID)
	}

	successIP := "198.51.100.78"
	success := sendLoginRequestWithMetadata(t, wrapped, successIP, userAgent, username, plainPassword)
	if success.Code != http.StatusOK {
		t.Fatalf("valid login status=%d body=%s, want 200", success.Code, success.Body.String())
	}
	if success.Header().Get("Cache-Control") != "no-store" || success.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("login success response cache headers: Cache-Control=%q Pragma=%q",
			success.Header().Get("Cache-Control"), success.Header().Get("Pragma"))
	}
	if cookie := getSessionCookie(t, success); cookie == nil || !cookie.HttpOnly || !cookie.Secure {
		t.Fatalf("successful login did not issue a secure HttpOnly session cookie: %#v", cookie)
	}
	successRequestID := success.Header().Get(auditlog.RequestIDHeader)
	if successRequestID == "" || successRequestID == "caller-supplied-request-id" {
		t.Fatalf("successful login did not use a server request ID: %q", successRequestID)
	}

	events := readAuthLoginAuditRows(t, ctx, db, userAgent)
	if len(events) != 4 {
		t.Fatalf("login audit event count=%d, want 4 (two invalid, one rate-limited, one success)", len(events))
	}
	reasons := map[string]int{}
	requestIDs := map[string]bool{}
	for _, event := range events {
		if event.actorLabel.Valid || event.entityType.Valid || event.entityID.Valid {
			t.Fatalf("login event included a credential-bearing actor label or entity reference: %#v", event)
		}
		if !event.requestID.Valid || event.requestID.String == "" || requestIDs[event.requestID.String] {
			t.Fatalf("audit request ID missing or duplicated: %#v", event.requestID)
		}
		requestIDs[event.requestID.String] = true
		if !event.userAgent.Valid || event.userAgent.String != userAgent {
			t.Fatalf("audit user agent mismatch: %#v", event.userAgent)
		}
		expectedIP := failureIP
		if event.action == "auth.login.succeeded" {
			expectedIP = successIP
		}
		actualIP := ""
		if event.ipAddress.Valid {
			actualIP = strings.SplitN(event.ipAddress.String, "/", 2)[0]
		}
		if actualIP != expectedIP {
			t.Fatalf("audit IP=%#v, want server-derived remote address %q (forwarded IP must be ignored)", event.ipAddress, expectedIP)
		}
		switch event.action {
		case "auth.login.failed":
			if event.actorType != string(auditlog.ActorAnonymous) || event.actorUserID.Valid {
				t.Fatalf("failed pre-authentication event actor was not anonymous: type=%q userID=%#v", event.actorType, event.actorUserID)
			}
			if event.outcome != string(auditlog.OutcomeFailure) || !event.reasonCode.Valid {
				t.Fatalf("invalid login failure audit outcome/reason: %#v", event)
			}
			reasons[event.reasonCode.String]++
		case "auth.login.succeeded":
			if event.actorType != string(auditlog.ActorUser) || !event.actorUserID.Valid || event.actorUserID.String != userID {
				t.Fatalf("successful login audit actor does not identify the authenticated user: type=%q userID=%#v want=%q", event.actorType, event.actorUserID, userID)
			}
			if event.outcome != string(auditlog.OutcomeSuccess) || !event.reasonCode.Valid || event.reasonCode.String != "credentials_verified" {
				t.Fatalf("invalid login success audit outcome/reason: %#v", event)
			}
			reasons[event.reasonCode.String]++
		default:
			t.Fatalf("unexpected login audit action %q", event.action)
		}
		if event.reasonCode.Valid && (strings.Contains(event.reasonCode.String, username) || strings.Contains(event.reasonCode.String, plainPassword)) {
			t.Fatalf("audit reason leaked credential material: %q", event.reasonCode.String)
		}
	}
	if reasons["invalid_credentials"] != 2 || reasons["rate_limited"] != 1 || reasons["credentials_verified"] != 1 {
		t.Fatalf("unexpected login audit reason counts: %#v", reasons)
	}
	if len(requestIDs) != 4 {
		t.Fatalf("unique request ID count=%d, want 4", len(requestIDs))
	}
	for _, requestID := range append(failureRequestIDs, limitedRequestID, successRequestID) {
		if !requestIDs[requestID] {
			t.Fatalf("response request ID %q has no matching audit event", requestID)
		}
	}
}

