package authz

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestAssignmentHTTPReturnsConflictForArchivedPeriodCreateAndRevoke(t *testing.T) {
	f := newFixture(t)
	periodID, _ := f.periodAndDivision(t, "assignment_http_archived")
	enableRoleAssignmentManagement(t, f, periodID)
	existingTargetID := createAssignmentTargetInPeriod(t, f.db, periodID)
	newTargetID := createAssignmentTargetInPeriod(t, f.db, periodID)

	assignments, err := NewAssignmentService(f.db, NewService(f.db))
	if err != nil {
		t.Fatal(err)
	}
	assignmentID, err := assignments.AssignRole(context.Background(), f.userID, RoleAssignmentInput{
		TargetUserID: existingTargetID,
		RoleCode: "anggota",
		Scope: Scope{Type: ScopePeriod, PeriodID: periodID},
		Reason: "Assignment created before the period was archived.",
	})
	if err != nil {
		t.Fatalf("create assignment before archival: %v", err)
	}
	if _, err := f.db.ExecContext(context.Background(),
		"UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", periodID); err != nil {
		t.Fatalf("archive assignment period: %v", err)
	}

	handler, err := NewAssignmentHTTPHandler(
		assignments,
		assignmentSessionStub{principal: session.Principal{UserID: f.userID}},
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	revokeRequest := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/admin/role-assignments/"+assignmentID+"/revoke",
		strings.NewReader("{\"reason\":\"Ordinary revocation after archive must conflict.\"}"),
	)
	revokeRequest.Header.Set("Content-Type", "application/json")
	revokeRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	revokeResponse := httptest.NewRecorder()
	mux.ServeHTTP(revokeResponse, revokeRequest)
	if revokeResponse.Code != http.StatusConflict {
		t.Fatalf("archived-period revoke status=%d body=%s, want 409", revokeResponse.Code, revokeResponse.Body.String())
	}

	createBody := "{\"target_user_id\":\"" + newTargetID + "\",\"role_code\":\"anggota\",\"scope_type\":\"period\",\"period_id\":\"" + periodID + "\",\"reason\":\"Create after archive must conflict.\"}"
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/admin/role-assignments", strings.NewReader(createBody))
	createRequest.Header.Set("Content-Type", "application/json")
	createRequest.AddCookie(&http.Cookie{Name: session.CookieName, Value: "valid-session-token"})
	createResponse := httptest.NewRecorder()
	mux.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusConflict {
		t.Fatalf("archived-period create status=%d body=%s, want 409", createResponse.Code, createResponse.Body.String())
	}

	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT revoked_at FROM access.user_role_assignments WHERE id=$1::uuid", assignmentID,
	).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("archived-period HTTP revoke changed assignment at %s", revokedAt.Time)
	}
	var newAssignmentCount, revokedAuditCount int
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM access.user_role_assignments WHERE user_id=$1::uuid AND period_id=$2::uuid AND role_id=(SELECT id FROM access.roles WHERE role_code='anggota')",
		newTargetID, periodID,
	).Scan(&newAssignmentCount); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM audit.events WHERE actor_user_id=$1::uuid AND action='authz.role_assignment.revoked' AND entity_id=$2::uuid",
		f.userID, assignmentID,
	).Scan(&revokedAuditCount); err != nil {
		t.Fatal(err)
	}
	if newAssignmentCount != 0 || revokedAuditCount != 0 {
		t.Fatalf("archived-period mutations persisted: new assignments=%d revoke success audits=%d, want 0 each",
			newAssignmentCount, revokedAuditCount)
	}
	var createPayload map[string]string
	if err := json.Unmarshal(createResponse.Body.Bytes(), &createPayload); err != nil {
		t.Fatalf("decode archived create error: %v", err)
	}
	if createPayload["error"] == "" {
		t.Fatalf("archived create response omitted stable error payload: %v", createPayload)
	}
}
