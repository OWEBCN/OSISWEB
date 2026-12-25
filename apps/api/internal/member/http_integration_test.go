package member

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func testOriginWrap(next http.Handler) http.Handler { return next }

type memberSessionStub struct {
	principal session.Principal
	err       error
}

func (s memberSessionStub) Authenticate(context.Context, string) (session.Principal, error) {
	return s.principal, s.err
}

type memberHTTPFixture struct {
	db          *sql.DB
	periodID    string
	targetID    string
	expiredID   string
	inactiveID  string
	outsideID   string
	pembinaID   string
	ketuaID     string
	secretaryID string
	treasurerID string
	adminID          string
	disabledID       string
	ketuaPositionCode string
}

func newMemberHTTPFixture(t *testing.T) *memberHTTPFixture {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv("OWEB_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set OWEB_TEST_DATABASE_URL to a dedicated PostgreSQL database ending in _test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open member HTTP test database: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		t.Fatalf("refusing to run member HTTP integration tests against database %q", databaseName)
	}

	f := &memberHTTPFixture{db: db}
	err = db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active' LIMIT 1").Scan(&f.periodID)
	if errors.Is(err, sql.ErrNoRows) {
		code := fmt.Sprintf("member_test_%d", time.Now().UnixNano())
		_, err = db.ExecContext(ctx, "INSERT INTO organization.periods (period_code,name,starts_on,status) VALUES ($1,'Member HTTP integration test period',CURRENT_DATE,'active') ON CONFLICT (status) WHERE status='active' DO NOTHING", code)
		if err == nil {
			err = db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active' LIMIT 1").Scan(&f.periodID)
		}
	}
	if err != nil {
		t.Fatalf("resolve active test period: %v", err)
	}

	f.targetID = f.createMember(t, f.periodID, "active", false)
	f.expiredID = f.createMember(t, f.periodID, "active", true)
	f.inactiveID = f.createMember(t, f.periodID, "inactive", false)
	draftCode := fmt.Sprintf("member_draft_%d", time.Now().UnixNano())
	var draftPeriodID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, 'Member HTTP draft period', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, draftCode).Scan(&draftPeriodID); err != nil {
		t.Fatalf("create draft period: %v", err)
	}
	f.outsideID = f.createMember(t, draftPeriodID, "active", false)

	positionSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	if len(positionSuffix) > 8 { positionSuffix = positionSuffix[len(positionSuffix)-8:] }
	f.ketuaPositionCode = "ketua_test_" + positionSuffix
	var positionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.positions (period_id, position_code, name, status)
		VALUES ($1::uuid, $2, 'Ketua OSIS test', 'active')
		RETURNING id::text
	`, f.periodID, f.ketuaPositionCode).Scan(&positionID); err != nil {
		t.Fatalf("create Ketua test position: %v", err)
	}
	ketuaMemberID := f.createMemberRecord(t, "active")
	var ketuaMembershipID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.memberships (member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, 'active', CURRENT_DATE)
		RETURNING id::text
	`, ketuaMemberID, f.periodID).Scan(&ketuaMembershipID); err != nil {
		t.Fatalf("create Ketua membership: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO organization.member_appointments
			(membership_id, period_id, position_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
	`, ketuaMembershipID, f.periodID, positionID); err != nil {
		t.Fatalf("create Ketua appointment: %v", err)
	}

	f.pembinaID = f.createRoleUser(t, "pembina", "")
	f.ketuaID = f.createRoleUser(t, "ketua_osis", ketuaMemberID)
	f.secretaryID = f.createRoleUser(t, "sekretaris", "")
	f.treasurerID = f.createRoleUser(t, "bendahara", "")
	f.adminID = f.createRoleUser(t, "admin", "")
	f.disabledID = f.createRoleUser(t, "pembina", "")
	if _, err := db.ExecContext(ctx, "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", f.disabledID); err != nil {
		t.Fatalf("disable test account: %v", err)
	}
	userIDs := []string{f.pembinaID, f.ketuaID, f.secretaryID, f.treasurerID, f.adminID, f.disabledID}
	t.Cleanup(func() {
		for _, userID := range userIDs {
			_, _ = db.ExecContext(context.Background(), "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", userID)
		}
	})

	return f
}

// createMember creates a member with either a current or expired membership.
func (f *memberHTTPFixture) createMember(t *testing.T, periodID, membershipStatus string, expired bool) string {
	t.Helper()
	memberID := f.createMemberRecord(t, "active")
	query := `
		INSERT INTO organization.memberships (member_id, period_id, status, starts_on)
		VALUES ($1::uuid, $2::uuid, $3, CURRENT_DATE)
	`
	if expired {
		query = `
			INSERT INTO organization.memberships (member_id, period_id, status, starts_on, ends_on)
			VALUES ($1::uuid, $2::uuid, $3, CURRENT_DATE - 10, CURRENT_DATE - 1)
		`
	}
	if _, err := f.db.ExecContext(context.Background(), query, memberID, periodID, membershipStatus); err != nil {
		t.Fatalf("create test membership: %v", err)
	}
	return memberID
}

func (f *memberHTTPFixture) createMemberRecord(t *testing.T, status string) string {
	t.Helper()
	var memberID string
	code := fmt.Sprintf("member_http_%d", time.Now().UnixNano())
	if err := f.db.QueryRowContext(context.Background(), `
		INSERT INTO organization.members (member_number, full_name, status)
		VALUES ($1, $1, $2)
		RETURNING id::text
	`, code, status).Scan(&memberID); err != nil {
		t.Fatalf("create test member: %v", err)
	}
	return memberID
}

func (f *memberHTTPFixture) createRoleUser(t *testing.T, roleCode, memberID string) string {
	t.Helper()
	ctx := context.Background()
	username := fmt.Sprintf("member_http_%s_%d", roleCode, time.Now().UnixNano())
	var userID, roleID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO identity.users (member_id, username, password_hash, status)
		VALUES (NULLIF($1, '')::uuid, $2, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, memberID, username).Scan(&userID); err != nil {
		t.Fatalf("create %s test user: %v", roleCode, err)
	}
	if err := f.db.QueryRowContext(ctx, "SELECT id::text FROM access.roles WHERE role_code=$1", roleCode).Scan(&roleID); err != nil {
		t.Fatalf("lookup %s role: %v", roleCode, err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments (user_id, role_id, scope_type, period_id)
		VALUES ($1::uuid, $2::uuid, 'period', $3::uuid)
	`, userID, roleID, f.periodID); err != nil {
		t.Fatalf("assign %s role: %v", roleCode, err)
	}
	return userID
}

func (f *memberHTTPFixture) request(t *testing.T, userID, path string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "member-http-test-session"})
	response := httptest.NewRecorder()
	// Use the same executive-position validation as production configuration.
	authorization, err := authz.NewServiceWithConfig(f.db, authz.Config{
		KetuaPositionCode: f.ketuaPositionCode,
		WakilPositionCode: "wakil_ketua_osis",
	})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(f.db, memberSessionStub{principal: session.Principal{UserID: userID}}, authorization, testOriginWrap)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	mux.ServeHTTP(response, request)
	return response
}

func TestMemberDirectoryHTTPUsesApprovedRolesAndActivePeriodScope(t *testing.T) {
	f := newMemberHTTPFixture(t)

	// A member's current-period history retains both ended and active appointment rows.
	var membershipID, positionID string
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT id::text FROM organization.memberships
		WHERE member_id=$1::uuid AND period_id=$2::uuid AND status='active'
	`, f.targetID, f.periodID).Scan(&membershipID); err != nil {
		t.Fatalf("lookup target membership: %v", err)
	}
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT id::text FROM organization.positions
		WHERE period_id=$1::uuid AND position_code=$2
	`, f.periodID, f.ketuaPositionCode).Scan(&positionID); err != nil {
		t.Fatalf("lookup test position: %v", err)
	}
	if _, err := f.db.ExecContext(context.Background(), `
		INSERT INTO organization.member_appointments
			(membership_id, period_id, position_id, status, starts_on, ends_on)
		VALUES
			($1::uuid, $2::uuid, $3::uuid, 'ended', CURRENT_DATE - 10, CURRENT_DATE - 1),
			($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE, NULL)
	`, membershipID, f.periodID, positionID); err != nil {
		t.Fatalf("create appointment history fixtures: %v", err)
	}

	var changeRequestID string
	if err := f.db.QueryRowContext(context.Background(), `
		INSERT INTO organization.member_change_requests
			(membership_id, period_id, submitted_by, requested_changes, reason, status, submitted_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, '{"membership_status":"completed"}'::jsonb,
		        'Masa keanggotaan telah selesai', 'awaiting_approval', CURRENT_TIMESTAMP)
		RETURNING id::text
	`, membershipID, f.periodID, f.ketuaID).Scan(&changeRequestID); err != nil {
		t.Fatalf("create membership change history fixture: %v", err)
	}
	if _, err := f.db.ExecContext(context.Background(), `
		INSERT INTO organization.member_change_request_events
			(request_id, actor_user_id, event_type, from_status, to_status, reason)
		VALUES ($1::uuid, $2::uuid, 'submitted', 'draft', 'awaiting_approval',
		        'Diajukan untuk ditinjau Pembina')
	`, changeRequestID, f.ketuaID); err != nil {
		t.Fatalf("create membership change event fixture: %v", err)
	}

	for _, actor := range []struct { label, userID string }{
		{label: "Pembina", userID: f.pembinaID},
		{label: "Ketua OSIS", userID: f.ketuaID},
	} {
		userID := actor.userID
		authorization, err := authz.NewServiceWithConfig(f.db, authz.Config{
			KetuaPositionCode: f.ketuaPositionCode,
			WakilPositionCode: "wakil_ketua_osis",
		})
		if err != nil { t.Fatal(err) }
		decision, err := authorization.Authorize(context.Background(), userID, "member.read", authz.Scope{Type: authz.ScopePeriod, PeriodID: f.periodID})
		if err != nil || !decision.Allowed {
			t.Fatalf("%s direct authorization failed: decision=%+v err=%v period=%s user=%s", actor.label, decision, err, f.periodID, userID)
		}
		handler, err := NewHandler(f.db, memberSessionStub{principal: session.Principal{UserID:userID}}, authorization, testOriginWrap)
		if err != nil { t.Fatal(err) }
		resolvedScope, scopeErr := handler.activePeriodScope(httptest.NewRequest(http.MethodGet, "/api/v1/organization/members", nil))
		if scopeErr != nil || resolvedScope.PeriodID != f.periodID {
			t.Fatalf("%s HTTP scope resolution mismatch: scope=%+v err=%v fixture_period=%s", actor.label, resolvedScope, scopeErr, f.periodID)
		}
		capability := f.request(t, userID, "/api/v1/organization/members/capability")
		if capability.Code != http.StatusOK || !strings.Contains(capability.Body.String(), `"can_read":true`) {
			t.Fatalf("%s member-read capability status=%d body=%s", actor.label, capability.Code, capability.Body.String())
		}
		list := f.request(t, userID, "/api/v1/organization/members")
		if list.Code != http.StatusOK {
			t.Fatalf("%s approved role list status=%d body=%s, want 200", actor.label, list.Code, list.Body.String())
		}
		if !strings.Contains(list.Body.String(), f.targetID) || !strings.Contains(list.Body.String(), `"public_id":"OID.`) || !strings.Contains(list.Body.String(), `"period_person_number":`) {
			t.Fatalf("active member list must expose permanent public ID and period person number without replacing internal UUID: %s", list.Body.String())
		}
		for _, hiddenID := range []string{f.expiredID, f.inactiveID, f.outsideID} {
			if strings.Contains(list.Body.String(), hiddenID) {
				t.Errorf("list disclosed non-current member %s: %s", hiddenID, list.Body.String())
			}
		}
		detail := f.request(t, userID, "/api/v1/organization/members/"+f.targetID)
		if detail.Code != http.StatusOK {
			t.Fatalf("approved role detail status=%d body=%s, want 200", detail.Code, detail.Body.String())
		}
		if !strings.Contains(detail.Body.String(), `"public_id":"OID.`) || !strings.Contains(detail.Body.String(), `"period_person_number":`) || !strings.Contains(detail.Body.String(), `"member_number":`) {
			t.Fatalf("member detail must expose immutable public identifiers and retain legacy member_number: %s", detail.Body.String())
		}
		history := f.request(t, userID, "/api/v1/organization/members/"+f.targetID+"/appointment-history")
		if history.Code != http.StatusOK {
			t.Fatalf("approved role appointment history status=%d body=%s, want 200", history.Code, history.Body.String())
		}
		changeHistory := f.request(t, userID, "/api/v1/organization/members/"+f.targetID+"/membership-change-history")
		if changeHistory.Code != http.StatusOK {
			t.Fatalf("approved role membership change history status=%d body=%s, want 200", changeHistory.Code, changeHistory.Body.String())
		}
		for name, response := range map[string]*httptest.ResponseRecorder{
			"member directory": list,
			"member detail": detail,
			"appointment history": history,
			"membership change history": changeHistory,
		} {
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s Cache-Control=%q, want no-store", name, got)
			}
			if got := response.Header().Get("Pragma"); got != "no-cache" {
				t.Errorf("%s Pragma=%q, want no-cache", name, got)
			}
		}
		if !strings.Contains(changeHistory.Body.String(), changeRequestID) ||
			!strings.Contains(changeHistory.Body.String(), "Masa keanggotaan telah selesai") ||
			!strings.Contains(changeHistory.Body.String(), `"event_type":"submitted"`) {
			t.Fatalf("membership change history must include request and immutable events: %s", changeHistory.Body.String())
		}
		if !strings.Contains(history.Body.String(), `"public_code":null`) ||
			!strings.Contains(history.Body.String(), `"status":"ended"`) ||
			!strings.Contains(history.Body.String(), `"status":"active"`) ||
			!strings.Contains(history.Body.String(), "Ketua OSIS test") {
			t.Fatalf("appointment history must retain ended and active placements: %s", history.Body.String())
		}
	}

	for role, userID := range map[string]string{
		"sekretaris": f.secretaryID,
		"bendahara": f.treasurerID,
		"technical admin": f.adminID,
		"inactive account": f.disabledID,
	} {
		capability := f.request(t, userID, "/api/v1/organization/members/capability")
		if capability.Code != http.StatusForbidden {
			t.Errorf("%s capability status=%d body=%s, want 403", role, capability.Code, capability.Body.String())
		}
		response := f.request(t, userID, "/api/v1/organization/members")
		if response.Code != http.StatusForbidden {
			t.Errorf("%s list status=%d body=%s, want 403", role, response.Code, response.Body.String())
		}
		detail := f.request(t, userID, "/api/v1/organization/members/"+f.targetID)
		if detail.Code != http.StatusForbidden {
			t.Errorf("%s detail status=%d body=%s, want 403", role, detail.Code, detail.Body.String())
		}
		history := f.request(t, userID, "/api/v1/organization/members/"+f.targetID+"/appointment-history")
		if history.Code != http.StatusForbidden {
			t.Errorf("%s appointment history status=%d body=%s, want 403", role, history.Code, history.Body.String())
		}
		changeHistory := f.request(t, userID, "/api/v1/organization/members/"+f.targetID+"/membership-change-history")
		if changeHistory.Code != http.StatusForbidden {
			t.Errorf("%s membership change history status=%d body=%s, want 403", role, changeHistory.Code, changeHistory.Body.String())
		}
	}

	// Membership rows can remain status='active' after their effective end date.
	// They must not authorize current-directory history reads or disclose old requests.
	var expiredMembershipID, expiredRequestID string
	if err := f.db.QueryRowContext(context.Background(), `
		SELECT id::text FROM organization.memberships
		WHERE member_id=$1::uuid AND period_id=$2::uuid AND status='active'
	`, f.expiredID, f.periodID).Scan(&expiredMembershipID); err != nil {
		t.Fatalf("lookup expired membership: %v", err)
	}
	if err := f.db.QueryRowContext(context.Background(), `
		INSERT INTO organization.member_change_requests
			(membership_id, period_id, submitted_by, requested_changes, reason, status, submitted_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, '{"membership_status":"completed"}'::jsonb,
		        'expired membership private history fixture', 'awaiting_approval', CURRENT_TIMESTAMP)
		RETURNING id::text
	`, expiredMembershipID, f.periodID, f.ketuaID).Scan(&expiredRequestID); err != nil {
		t.Fatalf("create expired membership change history fixture: %v", err)
	}
	for _, path := range []string{
		"/api/v1/organization/members/" + f.expiredID + "/appointment-history",
		"/api/v1/organization/members/" + f.expiredID + "/membership-change-history",
	} {
		response := f.request(t, f.pembinaID, path)
		if response.Code != http.StatusForbidden {
			t.Errorf("expired membership history %s status=%d body=%s, want 403", path, response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), expiredRequestID) || strings.Contains(response.Body.String(), "expired membership private history fixture") {
			t.Errorf("expired membership history disclosed private request data: %s", response.Body.String())
		}
	}

	for _, memberID := range []string{f.expiredID, f.inactiveID, f.outsideID} {
		response := f.request(t, f.pembinaID, "/api/v1/organization/members/"+memberID)
		if response.Code == http.StatusOK || strings.Contains(response.Body.String(), memberID) {
			t.Errorf("non-current member %s was disclosed: status=%d body=%s", memberID, response.Code, response.Body.String())
		}
	}
}

func TestMemberDirectoryHTTPRequiresSession(t *testing.T) {
	f := newMemberHTTPFixture(t)
	authorization := authz.NewService(f.db)
	handler, err := NewHandler(f.db, memberSessionStub{err: session.ErrUnauthenticated}, authorization, testOriginWrap)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/organization/members", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing session status=%d body=%s, want 401", response.Code, response.Body.String())
	}
}


func TestArchivedMemberHistoryHTTPUsesExplicitPeriodAndExistingPermission(t *testing.T) {
	f := newMemberHTTPFixture(t)
	ctx := context.Background()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil { t.Fatalf("begin archived period fixture transaction: %v", err) }
	defer tx.Rollback()

	// Keep the one-active-period invariant throughout the committed fixture.
	// The temporary status swap is uncommitted, so other test connections
	// continue to observe the original active period.
	if _, err := tx.ExecContext(ctx, "UPDATE organization.periods SET status='draft' WHERE id=$1::uuid AND status='active'", f.periodID); err != nil {
		t.Fatalf("temporarily release active period slot: %v", err)
	}
	code := fmt.Sprintf("ma_%d", time.Now().UnixNano())
	var archivedPeriodID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, 'Archived member history test period', CURRENT_DATE - 365, 'active')
		RETURNING id::text
	`, code).Scan(&archivedPeriodID); err != nil {
		t.Fatalf("create active period fixture: %v", err)
	}

	memberCode := fmt.Sprintf("m_%d", time.Now().UnixNano())
	var archivedMemberID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.members (member_number, full_name, status)
		VALUES ($1, 'Archived member history fixture', 'inactive')
		RETURNING id::text
	`, memberCode).Scan(&archivedMemberID); err != nil {
		t.Fatalf("create archived member fixture: %v", err)
	}
	var membershipID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.memberships (member_id, period_id, status, starts_on, ends_on)
		VALUES ($1::uuid, $2::uuid, 'inactive', CURRENT_DATE - 365, CURRENT_DATE - 1)
		RETURNING id::text
	`, archivedMemberID, archivedPeriodID).Scan(&membershipID); err != nil {
		t.Fatalf("create ended archived membership: %v", err)
	}
	positionCode := fmt.Sprintf("ap_%d", time.Now().UnixNano())
	var positionID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.positions (period_id, position_code, name, status)
		VALUES ($1::uuid, $2, 'Historical Chair', 'active')
		RETURNING id::text
	`, archivedPeriodID, positionCode).Scan(&positionID); err != nil {
		t.Fatalf("create archived position: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO organization.member_appointments
			(membership_id, period_id, position_id, status, starts_on, ends_on)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'ended', CURRENT_DATE - 300, CURRENT_DATE - 200)
	`, membershipID, archivedPeriodID, positionID); err != nil {
		t.Fatalf("create ended archived appointment: %v", err)
	}

	var pembinaRoleID string
	if err := tx.QueryRowContext(ctx, "SELECT id::text FROM access.roles WHERE role_code='pembina'").Scan(&pembinaRoleID); err != nil {
		t.Fatalf("lookup Pembina role: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments (user_id, role_id, scope_type, period_id)
		VALUES ($1::uuid, $2::uuid, 'period', $3::uuid)
	`, f.pembinaID, pembinaRoleID, archivedPeriodID); err != nil {
		t.Fatalf("assign existing member.read role to archived period: %v", err)
	}

	var requestID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_change_requests
			(membership_id, period_id, submitted_by, requested_changes, reason, status, submitted_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, '{"membership_status":"completed"}'::jsonb,
		        'Historical end-of-term update', 'awaiting_approval', CURRENT_TIMESTAMP)
		RETURNING id::text
	`, membershipID, archivedPeriodID, f.ketuaID).Scan(&requestID); err != nil {
		t.Fatalf("create archived membership change request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO organization.member_change_request_events
			(request_id, actor_user_id, event_type, from_status, to_status, reason)
		VALUES ($1::uuid, $2::uuid, 'submitted', 'draft', 'awaiting_approval', 'Historical request event')
	`, requestID, f.ketuaID); err != nil {
		t.Fatalf("create archived request event: %v", err)
	}

	var otherSubmitterRequestID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO organization.member_change_requests
			(membership_id, period_id, submitted_by, requested_changes, reason, status, submitted_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, '{"full_name":"Different submitter request"}'::jsonb,
		        'Private request belonging to another submitter', 'awaiting_approval', CURRENT_TIMESTAMP)
		RETURNING id::text
	`, membershipID, archivedPeriodID, f.pembinaID).Scan(&otherSubmitterRequestID); err != nil {
		t.Fatalf("create second submitter archived request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", archivedPeriodID); err != nil {
		t.Fatalf("archive historical fixture period: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE organization.periods SET status='active' WHERE id=$1::uuid", f.periodID); err != nil {
		t.Fatalf("restore original active period: %v", err)
	}
	if err := tx.Commit(); err != nil { t.Fatalf("commit archived history fixtures: %v", err) }

	appointmentPath := "/api/v1/organization/periods/" + archivedPeriodID + "/members/" + archivedMemberID + "/appointment-history"
	changePath := "/api/v1/organization/periods/" + archivedPeriodID + "/members/" + archivedMemberID + "/membership-change-history"
	appointment := f.request(t, f.pembinaID, appointmentPath)
	if appointment.Code != http.StatusOK || !strings.Contains(appointment.Body.String(), "Historical Chair") || !strings.Contains(appointment.Body.String(), `"status":"ended"`) {
		t.Fatalf("authorized archived appointment history status=%d body=%s", appointment.Code, appointment.Body.String())
	}
	change := f.request(t, f.pembinaID, changePath)
	if change.Code != http.StatusOK || !strings.Contains(change.Body.String(), requestID) ||
		!strings.Contains(change.Body.String(), "Historical end-of-term update") ||
		!strings.Contains(change.Body.String(), "Historical request event") {
		t.Fatalf("authorized archived membership history status=%d body=%s", change.Code, change.Body.String())
	}

	// Both archive history resources expose bounded, stable offset pagination.
	appointmentPage := f.request(t, f.pembinaID, appointmentPath+"?limit=1&offset=0")
	appointmentPastEnd := f.request(t, f.pembinaID, appointmentPath+"?limit=1&offset=1")
	if appointmentPage.Code != http.StatusOK || !strings.Contains(appointmentPage.Body.String(), `"limit":1`) ||
		!strings.Contains(appointmentPage.Body.String(), `"offset":0`) || !strings.Contains(appointmentPage.Body.String(), `"total":1`) ||
		strings.Count(appointmentPage.Body.String(), `"appointment_id"`) != 1 {
		t.Fatalf("archived appointment page metadata/content invalid: status=%d body=%s", appointmentPage.Code, appointmentPage.Body.String())
	}
	if appointmentPastEnd.Code != http.StatusOK || !strings.Contains(appointmentPastEnd.Body.String(), `"total":1`) ||
		!strings.Contains(appointmentPastEnd.Body.String(), `"items":[]`) {
		t.Fatalf("archived appointment page past end invalid: status=%d body=%s", appointmentPastEnd.Code, appointmentPastEnd.Body.String())
	}
	changeFirstPage := f.request(t, f.pembinaID, changePath+"?limit=1&offset=0")
	changeSecondPage := f.request(t, f.pembinaID, changePath+"?limit=1&offset=1")
	if changeFirstPage.Code != http.StatusOK || changeSecondPage.Code != http.StatusOK ||
		!strings.Contains(changeFirstPage.Body.String(), `"total":2`) || !strings.Contains(changeSecondPage.Body.String(), `"total":2`) ||
		strings.Count(changeFirstPage.Body.String(), `"request_id"`) != 1 || strings.Count(changeSecondPage.Body.String(), `"request_id"`) != 1 {
		t.Fatalf("archived membership history pagination invalid: first=%s second=%s", changeFirstPage.Body.String(), changeSecondPage.Body.String())
	}
	firstContainsPrimary := strings.Contains(changeFirstPage.Body.String(), requestID)
	secondContainsPrimary := strings.Contains(changeSecondPage.Body.String(), requestID)
	if firstContainsPrimary == secondContainsPrimary {
		t.Fatalf("stable pagination must place the same request on exactly one page: first=%s second=%s", changeFirstPage.Body.String(), changeSecondPage.Body.String())
	}
	for _, invalidPath := range []string{appointmentPath+"?limit=101", changePath+"?offset=-1"} {
		invalid := f.request(t, f.pembinaID, invalidPath)
		if invalid.Code != http.StatusBadRequest {
			t.Errorf("invalid pagination must fail with 400: path=%s status=%d body=%s", invalidPath, invalid.Code, invalid.Body.String())
		}
	}

	minePath := "/api/v1/organization/periods/" + archivedPeriodID + "/member-change-requests/mine"
	mine := f.request(t, f.ketuaID, minePath+"?limit=10&offset=0")
	if mine.Code != http.StatusOK || !strings.Contains(mine.Body.String(), requestID) ||
		strings.Contains(mine.Body.String(), otherSubmitterRequestID) ||
		strings.Contains(mine.Body.String(), "Private request belonging to another submitter") {
		t.Fatalf("archived personal history must include only the authenticated submitter's requests: status=%d body=%s", mine.Code, mine.Body.String())
	}
	if mine.Header().Get("Cache-Control") != "no-store" || mine.Header().Get("Pragma") != "no-cache" ||
		!strings.Contains(mine.Body.String(), "\"total\":1") {
		t.Fatalf("archived personal history headers/total invalid: headers=%v body=%s", mine.Header(), mine.Body.String())
	}
	otherMine := f.request(t, f.pembinaID, minePath)
	if otherMine.Code != http.StatusOK || !strings.Contains(otherMine.Body.String(), otherSubmitterRequestID) ||
		strings.Contains(otherMine.Body.String(), requestID) {
		t.Fatalf("second submitter must see only their own archived request: status=%d body=%s", otherMine.Code, otherMine.Body.String())
	}
	if invalid := f.request(t, f.ketuaID, "/api/v1/organization/periods/"+f.periodID+"/member-change-requests/mine"); invalid.Code != http.StatusNotFound {
		t.Errorf("active period must not use archived personal-history route: status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	var draftPeriodIDForHistory string
	if err := f.db.QueryRowContext(ctx, "SELECT period_id::text FROM organization.memberships WHERE member_id=$1::uuid", f.outsideID).Scan(&draftPeriodIDForHistory); err != nil {
		t.Fatalf("lookup draft period for archived personal-history denial: %v", err)
	}
	if invalid := f.request(t, f.ketuaID, "/api/v1/organization/periods/"+draftPeriodIDForHistory+"/member-change-requests/mine"); invalid.Code != http.StatusNotFound {
		t.Errorf("draft period must not use archived personal-history route: status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	if invalid := f.request(t, f.ketuaID, "/api/v1/organization/periods/not-a-uuid/member-change-requests/mine"); invalid.Code != http.StatusNotFound {
		t.Errorf("malformed period must fail closed: status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	for name, response := range map[string]*httptest.ResponseRecorder{"appointment history": appointment, "membership history": change} {
		if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Pragma") != "no-cache" {
			t.Errorf("%s did not retain private no-cache headers: %v", name, response.Header())
		}
	}

	otherPembina := f.createRoleUser(t, "pembina", "")
	for _, path := range []string{appointmentPath, changePath} {
		denied := f.request(t, otherPembina, path)
		if denied.Code != http.StatusForbidden {
			t.Errorf("cross-period Pembina access status=%d body=%s, want 403", denied.Code, denied.Body.String())
		}
	}
	_, _ = f.db.ExecContext(ctx, "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", otherPembina)

	for _, path := range []string{
		"/api/v1/organization/periods/" + archivedPeriodID + "/members/" + f.targetID + "/appointment-history",
		"/api/v1/organization/periods/" + archivedPeriodID + "/members/" + f.targetID + "/membership-change-history",
	} {
		mismatched := f.request(t, f.pembinaID, path)
		if mismatched.Code == http.StatusOK || strings.Contains(mismatched.Body.String(), f.targetID) {
			t.Errorf("mismatched member/period disclosed data: status=%d body=%s", mismatched.Code, mismatched.Body.String())
		}
	}
	for _, path := range []string{appointmentPath, changePath} {
		executive := f.request(t, f.ketuaID, path)
		if executive.Code != http.StatusForbidden {
			t.Errorf("archived read must not widen Ketua executive authority: status=%d body=%s", executive.Code, executive.Body.String())
		}
	}

	var draftPeriodID string
	if err := f.db.QueryRowContext(ctx, "SELECT period_id::text FROM organization.memberships WHERE member_id=$1::uuid", f.outsideID).Scan(&draftPeriodID); err != nil {
		t.Fatalf("lookup draft membership period: %v", err)
	}
	draftPath := "/api/v1/organization/periods/" + draftPeriodID + "/members/" + f.outsideID + "/appointment-history"
	draft := f.request(t, f.pembinaID, draftPath)
	if draft.Code == http.StatusOK || strings.Contains(draft.Body.String(), f.outsideID) {
		t.Errorf("draft-period history was exposed: status=%d body=%s", draft.Code, draft.Body.String())
	}
}
