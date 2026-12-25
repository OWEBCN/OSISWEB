package authn

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/mfa"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/password"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func addRecoveryRole(t *testing.T, ctx context.Context, db *sql.DB, userID, roleCode string) {
	t.Helper()
	var roleID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles (role_code, name, is_system)
		VALUES ($1, $1, TRUE)
		ON CONFLICT (role_code) DO UPDATE SET name = access.roles.name
		RETURNING id::text
	`, roleCode).Scan(&roleID); err != nil {
		t.Fatalf("create/read role %q: %v", roleCode, err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments (user_id, role_id, scope_type)
		VALUES ($1::uuid, $2::uuid, 'global')
	`, userID, roleID); err != nil {
		t.Fatalf("assign role %q: %v", roleCode, err)
	}
}

func enrollRecoveryTestMFA(t *testing.T, ctx context.Context, db *sql.DB, userID, username string) {
	t.Helper()
	key := []byte("01234567890123456789012345678901")
	service, err := mfa.NewService(db, key, "OWEB Recovery Test")
	if err != nil {
		t.Fatalf("create recovery MFA service: %v", err)
	}
	enrollment, err := service.StartEnrollment(ctx, userID, username)
	if err != nil {
		t.Fatalf("start recovery test MFA: %v", err)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enrollment.Secret)
	if err != nil {
		t.Fatalf("decode recovery test TOTP secret: %v", err)
	}
	step := time.Now().Unix() / 30
	code := testTOTP(secret, step)
	if _, err := service.ConfirmEnrollment(ctx, userID, code); err != nil {
		t.Fatalf("confirm recovery test MFA: %v", err)
	}
}

func createRecoveryOperator(t *testing.T, ctx context.Context, db *sql.DB, roles ...string) (string, *http.Cookie) {
	t.Helper()
	username := fmt.Sprintf("recovery_operator_%d", time.Now().UnixNano())
	userID := createAuthTestUser(t, ctx, db, username, "recovery operator password")
	for _, role := range roles {
		addRecoveryRole(t, ctx, db, userID, role)
	}
	enrollRecoveryTestMFA(t, ctx, db, userID, username)

	sessions := session.NewService(db)
	actorCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: userID, Type: auditlog.ActorUser})
	token, err := sessions.Issue(actorCtx, userID, "recovery integration test")
	if err != nil {
		t.Fatalf("issue operator session: %v", err)
	}
	principal, err := sessions.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("authenticate operator session: %v", err)
	}
	response := httptest.NewRecorder()
	if err := session.SetCookie(response, token, principal.ExpiresAt); err != nil {
		t.Fatalf("set operator session cookie: %v", err)
	}
	var cookie *http.Cookie
	for _, candidate := range response.Result().Cookies() {
		if candidate.Name == session.CookieName {
			cookie = candidate
		}
	}
	if cookie == nil {
		t.Fatal("operator session cookie was not created")
	}
	return userID, cookie
}

func createRecoveryTargetSession(t *testing.T, ctx context.Context, db *sql.DB, userID string) (*http.Cookie, *session.Service) {
	t.Helper()
	sessions := session.NewService(db)
	actorCtx := auditlog.WithActor(ctx, auditlog.Actor{UserID: userID, Type: auditlog.ActorUser})
	token, err := sessions.Issue(actorCtx, userID, "recovery target test")
	if err != nil {
		t.Fatalf("issue target session: %v", err)
	}
	principal, err := sessions.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("authenticate target session: %v", err)
	}
	response := httptest.NewRecorder()
	if err := session.SetCookie(response, token, principal.ExpiresAt); err != nil {
		t.Fatalf("set target session cookie: %v", err)
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == session.CookieName {
			return cookie, sessions
		}
	}
	t.Fatal("target session cookie was not created")
	return nil, sessions
}

func recoveryHTTPHandler(t *testing.T, db *sql.DB) http.Handler {
	t.Helper()
	handler, _ := newTestHandler(t, db)
	mux := http.NewServeMux()
	handler.Register(mux)
	return auditlog.HTTPMiddleware(mux)
}

func TestUserPasswordChangeRevokesSessionsAndRequiresNewLogin(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	username := fmt.Sprintf("password_change_%d", time.Now().UnixNano())
	oldPassword := "old password used for test"
	newPassword := "new password is long enough"
	userID := createAuthTestUser(t, ctx, db, username, oldPassword)
	cookie, sessions := createRecoveryTargetSession(t, ctx, db, userID)
	handler := recoveryHTTPHandler(t, db)

	response := authRequest(t, handler, http.MethodPost, "/api/v1/auth/password/change",
		fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, oldPassword, newPassword), cookie)
	if response.Code != http.StatusNoContent {
		t.Fatalf("password change status = %d, body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("successful password change cache headers: Cache-Control=%q Pragma=%q", response.Header().Get("Cache-Control"), response.Header().Get("Pragma"))
	}
	if response.Body.Len() != 0 {
		t.Fatalf("successful password change must not return credential data: %q", response.Body.String())
	}
	var auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE action='auth.password.changed' AND entity_type='user' AND entity_id=$1::uuid
	`, userID).Scan(&auditCount); err != nil {
		t.Fatalf("count password-change audit events: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("password-change audit event count=%d, want exactly one", auditCount)
	}
	var actorID, actorType, action, entityType, entityID, outcome, reasonCode string
	var requestID sql.NullString
	var actorLabel sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT actor_user_id::text,actor_type,action,entity_type,entity_id::text,outcome,reason_code,request_id,actor_label
		FROM audit.events
		WHERE action='auth.password.changed' AND entity_type='user' AND entity_id=$1::uuid
	`, userID).Scan(
		&actorID, &actorType, &action, &entityType, &entityID,
		&outcome, &reasonCode, &requestID, &actorLabel,
	); err != nil {
		t.Fatalf("read password-change audit event: %v", err)
	}
	if actorID != userID || actorType != string(auditlog.ActorUser) || action != "auth.password.changed" ||
		entityType != "user" || entityID != userID || outcome != string(auditlog.OutcomeSuccess) ||
		reasonCode != "user_initiated_change" {
		t.Fatalf(
			"unexpected password-change audit actor/event: actor=%q type=%q action=%q entity=%q/%q outcome=%q reason=%q",
			actorID, actorType, action, entityType, entityID, outcome, reasonCode,
		)
	}
	if !requestID.Valid || requestID.String == "" || requestID.String != response.Header().Get(auditlog.RequestIDHeader) {
		t.Fatalf("password-change audit request ID=%#v does not match response request ID %q", requestID, response.Header().Get(auditlog.RequestIDHeader))
	}
	if actorLabel.Valid && (strings.Contains(actorLabel.String, oldPassword) || strings.Contains(actorLabel.String, newPassword)) {
		t.Fatal("password-change audit actor label leaked credential material")
	}
	cleared := getSessionCookie(t, response)
	if cleared.MaxAge != -1 || cleared.Value != "" {
		t.Fatal("password change must clear the current session cookie")
	}
	if _, err := sessions.Authenticate(ctx, cookie.Value); !errors.Is(err, session.ErrUnauthenticated) {
		t.Fatalf("old session authentication error = %v, want ErrUnauthenticated", err)
	}

	var storedHash string
	var mustChange bool
	if err := db.QueryRowContext(ctx, "SELECT password_hash, must_change_password FROM identity.users WHERE id=$1::uuid", userID).Scan(&storedHash, &mustChange); err != nil {
		t.Fatal(err)
	}
	if mustChange {
		t.Fatal("self-service password change should clear must_change_password")
	}
	if ok, err := password.Verify(storedHash, newPassword); err != nil || !ok {
		t.Fatalf("new password verification ok=%v err=%v", ok, err)
	}
	if ok, err := password.Verify(storedHash, oldPassword); err != nil || ok {
		t.Fatalf("old password verification ok=%v err=%v, want mismatch", ok, err)
	}
}

func TestUserPasswordChangeRejectsInvalidRequestsWithoutMutatingCredentialsOrSession(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	username := fmt.Sprintf("password_change_negative_%d", time.Now().UnixNano())
	oldPassword := "old password used for test"
	userID := createAuthTestUser(t, ctx, db, username, oldPassword)
	cookie, sessions := createRecoveryTargetSession(t, ctx, db, userID)
	handler := recoveryHTTPHandler(t, db)

	tests := []struct {
		name string
		body string
		want int
	}{
		{name: "incorrect current password", body: `{"current_password":"incorrect","new_password":"new password is long enough"}`, want: http.StatusUnauthorized},
		{name: "same password", body: fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, oldPassword, oldPassword), want: http.StatusBadRequest},
		{name: "weak new password", body: fmt.Sprintf(`{"current_password":%q,"new_password":"short"}`, oldPassword), want: http.StatusBadRequest},
		{name: "unknown field", body: fmt.Sprintf(`{"current_password":%q,"new_password":"new password is long enough","unexpected":true}`, oldPassword), want: http.StatusBadRequest},
		{name: "multiple JSON values", body: fmt.Sprintf(`{"current_password":%q,"new_password":"new password is long enough"} {}`, oldPassword), want: http.StatusBadRequest},
		{name: "malformed JSON", body: `{"current_password":`, want: http.StatusBadRequest},
		{name: "oversized body", body: string(bytes.Repeat([]byte("x"), maxRequestBody+1)), want: http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := authRequest(t, handler, http.MethodPost, "/api/v1/auth/password/change", test.body, cookie)
			if response.Code != test.want {
				t.Fatalf("status=%d, want %d; body=%s", response.Code, test.want, response.Body.String())
			}
			if _, err := sessions.Authenticate(ctx, cookie.Value); err != nil {
				t.Fatalf("failed request must preserve the existing session: %v", err)
			}
			var storedHash string
			if err := db.QueryRowContext(ctx, "SELECT password_hash FROM identity.users WHERE id=$1::uuid", userID).Scan(&storedHash); err != nil {
				t.Fatal(err)
			}
			if ok, err := password.Verify(storedHash, oldPassword); err != nil || !ok {
				t.Fatalf("failed request changed the password hash: verify=%v err=%v", ok, err)
			}
		})
	}
}

func TestAdminPasswordRecoveryRecordsOperatorAndRevokesTargetSessions(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	adminID, adminCookie := createRecoveryOperator(t, ctx, db, "admin")
	targetUsername := fmt.Sprintf("recovery_target_%d", time.Now().UnixNano())
	targetID := createAuthTestUser(t, ctx, db, targetUsername, "target old password")
	targetCookie, targetSessions := createRecoveryTargetSession(t, ctx, db, targetID)
	handler := recoveryHTTPHandler(t, db)
	newPassword := "administrator reset password"

	response := authRequest(t, handler, http.MethodPost,
		"/api/v1/admin/users/"+targetID+"/recover-password",
		fmt.Sprintf(`{"new_password":%q,"reason":%q,"verification_method":"in_person"}`,
			newPassword, "Identity checked in person with school administrator."), adminCookie)
	if response.Code != http.StatusOK {
		t.Fatalf("admin recovery status = %d, body = %s", response.Code, response.Body.String())
	}
	var body struct {
		RecoveryRecordID string `json:"recovery_record_id"`
		MustChange bool `json:"must_change_password"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.RecoveryRecordID == "" || !body.MustChange {
		t.Fatalf("unexpected recovery response: %+v", body)
	}

	var operatorID, storedTarget, method, reason, status string
	if err := db.QueryRowContext(ctx, `
		SELECT operator_user_id::text, target_user_id::text, verification_method, reason, status
		FROM identity.account_recovery_records WHERE id=$1::uuid
	`, body.RecoveryRecordID).Scan(&operatorID, &storedTarget, &method, &reason, &status); err != nil {
		t.Fatal(err)
	}
	if operatorID != adminID || storedTarget != targetID || method != "in_person" || status != "completed" ||
		reason != "Identity checked in person with school administrator." {
		t.Fatalf("recovery record mismatch: operator=%s target=%s method=%s status=%s reason=%q",
			operatorID, storedTarget, method, status, reason)
	}
	var storedHash string
	var mustChange bool
	if err := db.QueryRowContext(ctx, "SELECT password_hash, must_change_password FROM identity.users WHERE id=$1::uuid", targetID).Scan(&storedHash, &mustChange); err != nil {
		t.Fatal(err)
	}
	if !mustChange {
		t.Fatal("administrative reset must require password change at next login")
	}
	if ok, err := password.Verify(storedHash, newPassword); err != nil || !ok {
		t.Fatalf("recovered password verification ok=%v err=%v", ok, err)
	}
	if _, err := targetSessions.Authenticate(ctx, targetCookie.Value); !errors.Is(err, session.ErrUnauthenticated) {
		t.Fatalf("target session after recovery error = %v, want ErrUnauthenticated", err)
	}

	self := authRequest(t, handler, http.MethodPost,
		"/api/v1/admin/users/"+adminID+"/recover-password",
		fmt.Sprintf(`{"new_password":%q,"reason":%q,"verification_method":"in_person"}`,
			newPassword, "Attempted self recovery must be blocked."), adminCookie)
	if self.Code != http.StatusForbidden {
		t.Fatalf("admin self-recovery status = %d, want 403", self.Code)
	}
}

func TestPembinaCanListOnlyActivePendingMFAResetRequests(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminID, adminCookie := createRecoveryOperator(t, ctx, db, "admin")
	_, pembinaCookie := createRecoveryOperator(t, ctx, db, "pembina")
	_, nonPembinaCookie := createRecoveryOperator(t, ctx, db, "admin")
	targetUsername := fmt.Sprintf("mfa_list_target_%d", time.Now().UnixNano())
	targetID := createAuthTestUser(t, ctx, db, targetUsername, "target account password")
	handler := recoveryHTTPHandler(t, db)

	requestBody := fmt.Sprintf(`{"reason":%q,"verification_method":"school_admin"}`,
		"Target lost their authenticator and identity was verified.")
	created := authRequest(t, handler, http.MethodPost,
		"/api/v1/admin/users/"+targetID+"/mfa-reset-requests", requestBody, adminCookie)
	if created.Code != http.StatusAccepted {
		t.Fatalf("create MFA reset request status = %d, body = %s", created.Code, created.Body.String())
	}
	var createdBody struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatal(err)
	}
	if createdBody.RequestID == "" {
		t.Fatal("MFA reset request ID is empty")
	}

	forbidden := authRequest(t, handler, http.MethodGet,
		"/api/v1/pembina/mfa-reset-requests", "", nonPembinaCookie)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-Pembina list status = %d, want 403", forbidden.Code)
	}

	response := authRequest(t, handler, http.MethodGet,
		"/api/v1/pembina/mfa-reset-requests", "", pembinaCookie)
	if response.Code != http.StatusOK {
		t.Fatalf("Pembina list status = %d, body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("pending MFA reset list must not be cached")
	}
	var body struct {
		Requests []pendingMFAResetItem `json:"requests"`
		HasMore  bool                  `json:"has_more"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.HasMore || len(body.Requests) != 1 {
		t.Fatalf("unexpected pending MFA reset list: has_more=%v requests=%+v", body.HasMore, body.Requests)
	}
	item := body.Requests[0]
	if item.RequestID != createdBody.RequestID ||
		item.RequesterUsername == "" ||
		item.TargetUsername != targetUsername ||
		item.Reason != "Target lost their authenticator and identity was verified." ||
		item.VerificationMethod != "school_admin" ||
		item.CreatedAt.IsZero() ||
		item.ExpiresAt.IsZero() {
		t.Fatalf("pending MFA reset item mismatch: %+v", item)
	}

	// The endpoint returns request metadata, never password, MFA secret, or recovery-code material.
	if bytes.Contains(response.Body.Bytes(), []byte("secret_ciphertext")) ||
		bytes.Contains(response.Body.Bytes(), []byte("recovery_code")) {
		t.Fatal("pending MFA reset list exposed authentication secret material")
	}
	_ = adminID
}

func TestAdminMFAResetRequiresDistinctPembinaApproval(t *testing.T) {
	db := openAuthTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	adminID, adminCookie := createRecoveryOperator(t, ctx, db, "admin", "pembina")
	pembinaID, pembinaCookie := createRecoveryOperator(t, ctx, db, "pembina")
	targetUsername := fmt.Sprintf("mfa_reset_target_%d", time.Now().UnixNano())
	targetID := createAuthTestUser(t, ctx, db, targetUsername, "target account password")
	enrollRecoveryTestMFA(t, ctx, db, targetID, targetUsername)
	targetCookie, targetSessions := createRecoveryTargetSession(t, ctx, db, targetID)
	_ = targetCookie

	mfaService, err := mfa.NewService(db, []byte("01234567890123456789012345678901"), "OWEB Test")
	if err != nil {
		t.Fatal(err)
	}
	if active, err := mfaService.HasActiveFactor(ctx, targetID); err != nil || !active {
		t.Fatalf("target should have active MFA before reset; active=%v err=%v", active, err)
	}
	handler := recoveryHTTPHandler(t, db)
	requestBody := fmt.Sprintf(`{"reason":%q,"verification_method":"school_admin"}`,
		"Target lost their authenticator; identity verified with school administration.")
	request := authRequest(t, handler, http.MethodPost,
		"/api/v1/admin/users/"+targetID+"/mfa-reset-requests", requestBody, adminCookie)
	if request.Code != http.StatusAccepted {
		t.Fatalf("MFA reset request status = %d, body = %s", request.Code, request.Body.String())
	}
	var requestResult struct {
		RequestID string `json:"request_id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(request.Body.Bytes(), &requestResult); err != nil {
		t.Fatal(err)
	}
	if requestResult.RequestID == "" || requestResult.Status != "pending" {
		t.Fatalf("unexpected MFA reset request response: %+v", requestResult)
	}

	selfApproval := authRequest(t, handler, http.MethodPost,
		"/api/v1/pembina/mfa-reset-requests/"+requestResult.RequestID+"/approve",
		fmt.Sprintf(`{"review_reason":%q}`, "Self approval is prohibited by policy."), adminCookie)
	if selfApproval.Code != http.StatusForbidden {
		t.Fatalf("requesting Admin self-approval status = %d, want 403", selfApproval.Code)
	}

	approval := authRequest(t, handler, http.MethodPost,
		"/api/v1/pembina/mfa-reset-requests/"+requestResult.RequestID+"/approve",
		fmt.Sprintf(`{"review_reason":%q}`, "Reviewed identity verification and approved reset."), pembinaCookie)
	if approval.Code != http.StatusOK {
		t.Fatalf("Pembina approval status = %d, body = %s", approval.Code, approval.Body.String())
	}
	var decision struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(approval.Body.Bytes(), &decision); err != nil {
		t.Fatal(err)
	}
	if decision.Status != "completed" {
		t.Fatalf("MFA reset status = %q, want completed", decision.Status)
	}
	if active, err := mfaService.HasActiveFactor(ctx, targetID); err != nil || active {
		t.Fatalf("MFA factor should be disabled after approval; active=%v err=%v", active, err)
	}
	var remainingCodes int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM identity.mfa_recovery_codes AS rc
		INNER JOIN identity.mfa_factors AS mf ON mf.id=rc.factor_id
		WHERE mf.user_id=$1::uuid
	`, targetID).Scan(&remainingCodes); err != nil {
		t.Fatal(err)
	}
	if remainingCodes != 0 {
		t.Fatalf("MFA reset should remove old recovery codes, found %d", remainingCodes)
	}
	if _, err := targetSessions.Authenticate(ctx, targetCookie.Value); !errors.Is(err, session.ErrUnauthenticated) {
		t.Fatalf("target session after MFA reset error = %v, want ErrUnauthenticated", err)
	}

	var storedRequester, storedReviewer, storedStatus string
	if err := db.QueryRowContext(ctx, `
		SELECT operator_user_id::text, reviewed_by_user_id::text, status
		FROM identity.account_recovery_records WHERE id=$1::uuid
	`, requestResult.RequestID).Scan(&storedRequester, &storedReviewer, &storedStatus); err != nil {
		t.Fatal(err)
	}
	if storedRequester != adminID || storedReviewer != pembinaID || storedStatus != "completed" {
		t.Fatalf("MFA reset reviewer record mismatch: requester=%s reviewer=%s status=%s", storedRequester, storedReviewer, storedStatus)
	}
}
