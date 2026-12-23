package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/auditlog"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type executiveFixture struct {
	grantorID       string
	grantorPosition string
	delegateID      string
	delegatePosition string
	periodID        string
	divisionID      string
	delegationID    string
	grantorAppointmentID string
	delegateAppointmentID string
	config          Config
}

func setupExecutiveDelegation(t *testing.T, f *fixture, delegationScope ScopeType, delegable bool) executiveFixture {
	t.Helper()
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	positionSuffix := suffix
	if len(positionSuffix) > 8 {
		positionSuffix = positionSuffix[len(positionSuffix)-8:]
	}
	ketuaCode := "ketua_test_" + positionSuffix
	wakilCode := "wakil_test_" + positionSuffix

	var periodID string
	err := f.db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active' LIMIT 1").Scan(&periodID)
	if errors.Is(err, sql.ErrNoRows) {
		periodCode := "azd_" + positionSuffix
		if _, err := f.db.ExecContext(ctx, "INSERT INTO organization.periods (period_code,name,starts_on,status) VALUES ($1,'Authorization delegation test period',CURRENT_DATE,'active') ON CONFLICT (status) WHERE status='active' DO NOTHING", periodCode); err != nil {
			t.Fatalf("ensure active authorization test period: %v", err)
		}
		if err := f.db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active' LIMIT 1").Scan(&periodID); err != nil {
			t.Fatalf("resolve active authorization test period: %v", err)
		}
	} else if err != nil {
		t.Fatalf("lookup active organization period: %v", err)
	}

	var grantorID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO identity.users (username, password_hash, status)
		VALUES ($1, 'integration-test-placeholder', 'active')
		RETURNING id::text
	`, "ketua_test_"+suffix).Scan(&grantorID); err != nil {
		t.Fatalf("create Ketua test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = f.db.ExecContext(context.Background(), "UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", grantorID)
	})

	grantorMemberID := createExecutiveMember(t, f.db, grantorID, "Ketua Test "+suffix, periodID, ketuaCode)
	delegateMemberID := createExecutiveMember(t, f.db, f.userID, "Wakil Test "+suffix, periodID, wakilCode)
	_ = grantorMemberID
	_ = delegateMemberID

	var divisionID string
	if delegationScope == ScopeDivision {
		divisionID = f.divisionInPeriod(t, periodID)
	}
	resourcePeriodID := periodID
	if delegationScope == ScopeGlobal {
		resourcePeriodID = ""
	}

	if _, err := f.db.ExecContext(ctx, "UPDATE access.permissions SET is_delegable=$2 WHERE permission_code=$1", f.permissionCode, delegable); err != nil {
		t.Fatalf("set test permission delegable=%v: %v", delegable, err)
	}

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin delegation fixture transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var delegationID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO access.delegations (
			grantor_user_id, delegate_user_id, scope_type,
			period_id, division_id, grant_period_id, starts_at, ends_at, created_by, reason
		)
		VALUES (
			$1::uuid, $2::uuid, $3,
			NULLIF($4, '')::uuid, NULLIF($5, '')::uuid, $6::uuid,
			clock_timestamp() - INTERVAL '1 minute',
			clock_timestamp() + INTERVAL '1 hour',
			$1::uuid, 'Delegation integration test with explicit approval'
		)
		RETURNING id::text
	`, grantorID, f.userID, string(delegationScope), resourcePeriodID, divisionID, periodID).Scan(&delegationID)
	if err != nil {
		t.Fatalf("create delegation: %v", err)
	}

	if delegable {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO access.delegation_permissions (delegation_id, permission_id)
			SELECT $1::uuid, id
			FROM access.permissions
			WHERE permission_code = $2
		`, delegationID, f.permissionCode); err != nil {
			t.Fatalf("attach delegable permission to delegation: %v", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO access.delegation_events (
			delegation_id, event_type, actor_user_id, grant_period_id,
			revision_number, before_state, after_state, reason
		)
		VALUES ($1::uuid, 'created', $2::uuid, $3::uuid, 1, NULL,
			access.delegation_state_snapshot($1::uuid), 'Integration fixture creation')
	`, delegationID, grantorID, periodID); err != nil {
		t.Fatalf("append delegation creation event: %v", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit delegation fixture: %v", err)
	}

	var grantorAppointmentID, delegateAppointmentID string
	if err := f.db.QueryRowContext(ctx, `
		SELECT id::text FROM organization.member_appointments
		WHERE membership_id = (
			SELECT membership.id
			FROM organization.memberships AS membership
			INNER JOIN organization.members AS member ON member.id=membership.member_id
			WHERE member.id = $1::uuid AND membership.period_id=$2::uuid
		)
	`, grantorMemberID, periodID).Scan(&grantorAppointmentID); err != nil {
		t.Fatalf("lookup grantor appointment: %v", err)
	}
	if err := f.db.QueryRowContext(ctx, `
		SELECT id::text FROM organization.member_appointments
		WHERE membership_id = (
			SELECT membership.id
			FROM organization.memberships AS membership
			INNER JOIN organization.members AS member ON member.id=membership.member_id
			WHERE member.id = $1::uuid AND membership.period_id=$2::uuid
		)
	`, delegateMemberID, periodID).Scan(&delegateAppointmentID); err != nil {
		t.Fatalf("lookup delegate appointment: %v", err)
	}

	return executiveFixture{
		grantorID: grantorID,
		grantorPosition: ketuaCode,
		delegateID: f.userID,
		delegatePosition: wakilCode,
		periodID: periodID,
		divisionID: divisionID,
		delegationID: delegationID,
		grantorAppointmentID: grantorAppointmentID,
		delegateAppointmentID: delegateAppointmentID,
		config: Config{KetuaPositionCode: ketuaCode, WakilPositionCode: wakilCode},
	}
}

func createExecutiveMember(t *testing.T, db *sql.DB, userID, fullName, periodID, positionCode string) string {
	t.Helper()
	ctx := context.Background()
	var memberID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.members (full_name, status)
		VALUES ($1, 'active')
		RETURNING id::text
	`, fullName).Scan(&memberID); err != nil {
		t.Fatalf("create executive test member: %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE identity.users SET member_id=$2::uuid WHERE id=$1::uuid", userID, memberID); err != nil {
		t.Fatalf("link user to executive member: %v", err)
	}
	var membershipID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.memberships (member_id, period_id, status)
		VALUES ($1::uuid, $2::uuid, 'active')
		RETURNING id::text
	`, memberID, periodID).Scan(&membershipID); err != nil {
		t.Fatalf("create executive test membership: %v", err)
	}
	var positionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.positions (period_id, position_code, name, status)
		VALUES ($1::uuid, $2, $2, 'active')
		RETURNING id::text
	`, periodID, positionCode).Scan(&positionID); err != nil {
		t.Fatalf("create executive test position: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO organization.member_appointments (
			membership_id, period_id, position_id, status, starts_on
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'active', CURRENT_DATE)
	`, membershipID, periodID, positionID); err != nil {
		t.Fatalf("create executive test appointment: %v", err)
	}
	return memberID
}

func configuredDelegationService(t *testing.T, f *fixture, executive executiveFixture) *Service {
	t.Helper()
	service, err := NewServiceWithConfig(f.db, executive.config)
	if err != nil {
		t.Fatalf("NewServiceWithConfig: %v", err)
	}
	return service
}

func TestDelegationAllowsOnlyExactDelegablePermissionAndRecordsGrantor(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})

	decision, err := service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopeDivision, PeriodID: executive.periodID, DivisionID: f.divisionInPeriod(t, executive.periodID)})
	if err != nil {
		t.Fatalf("Authorize delegated division permission: %v", err)
	}
	if !decision.Allowed || !decision.Delegated {
		t.Fatalf("expected delegated authorization decision, got %+v", decision)
	}
	if decision.DelegationID != executive.delegationID || decision.GrantorUserID != executive.grantorID {
		t.Fatalf("delegation identity mismatch: %+v", decision)
	}

	otherPeriodID, _ := f.periodAndDivision(t, "other_scope")
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopePeriod, PeriodID: otherPeriodID})
	if err != nil {
		t.Fatalf("Authorize outside delegated period: %v", err)
	}
	if decision.Allowed {
		t.Fatal("period delegation must not grant access to a different period")
	}
}

func TestDivisionDelegationCannotExpandToSiblingDivision(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopeDivision, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})

	decision, err := service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopeDivision, PeriodID: executive.periodID, DivisionID: executive.divisionID})
	if err != nil || !decision.Allowed || !decision.Delegated {
		t.Fatalf("exact division delegation decision=%+v err=%v", decision, err)
	}
	siblingDivisionID := f.divisionInPeriod(t, executive.periodID)
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopeDivision, PeriodID: executive.periodID, DivisionID: siblingDivisionID})
	if err != nil {
		t.Fatalf("Authorize sibling division: %v", err)
	}
	if decision.Allowed {
		t.Fatal("division delegation must not grant access to sibling division")
	}
}

func TestDelegationStopsWhenAppointmentIsEndedOrDelegationIsRevoked(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	scope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}

	decision, err := service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil || !decision.Allowed {
		t.Fatalf("valid delegation should allow access: decision=%+v err=%v", decision, err)
	}
	if _, err := f.db.ExecContext(ctx, "UPDATE organization.member_appointments SET status='ended', ends_on=CURRENT_DATE WHERE id=$1::uuid", executive.delegateAppointmentID); err != nil {
		t.Fatal(err)
	}
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("Authorize after Wakil appointment ended: %v", err)
	}
	if decision.Allowed {
		t.Fatal("ended Wakil appointment must invalidate delegated access")
	}
	if _, err := f.db.ExecContext(ctx, "UPDATE organization.member_appointments SET status='active', ends_on=NULL WHERE id=$1::uuid", executive.delegateAppointmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO access.delegation_events (
			delegation_id, event_type, actor_user_id, grant_period_id,
			revision_number, before_state, after_state, reason
		)
		VALUES ($1::uuid, 'revoked', $2::uuid, $3::uuid, 2,
			jsonb_build_object('fixture', 'created'),
			jsonb_build_object('fixture', 'revoked'),
			'Integration test revocation')
	`, executive.delegationID, executive.grantorID, executive.periodID); err != nil {
		t.Fatal(err)
	}
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("Authorize after delegation revocation: %v", err)
	}
	if decision.Allowed {
		t.Fatal("revoked delegation must deny access")
	}
}

func TestNonDelegablePermissionCannotBeAttachedToDelegation(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, false)
	_, err := f.db.ExecContext(context.Background(), `
		INSERT INTO access.delegation_permissions (delegation_id, permission_id)
		SELECT $1::uuid, id
		FROM access.permissions
		WHERE permission_code = $2
	`, executive.delegationID, f.permissionCode)
	if err == nil {
		t.Fatal("database trigger must reject non-delegable permission")
	}
	service := configuredDelegationService(t, f, executive)
	decision, err := service.Authorize(context.Background(), f.userID, f.permissionCode, Scope{Type: ScopePeriod, PeriodID: executive.periodID})
	if err != nil {
		t.Fatalf("Authorize non-delegable permission: %v", err)
	}
	if decision.Allowed {
		t.Fatal("non-delegable permission must not be authorized through delegation")
	}
}

func TestDelegationRequiresBothCurrentExecutivePositions(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	scope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}

	if _, err := f.db.ExecContext(ctx, "UPDATE organization.member_appointments SET status='ended', ends_on=CURRENT_DATE WHERE id=$1::uuid", executive.grantorAppointmentID); err != nil {
		t.Fatal(err)
	}
	decision, err := service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("Authorize without current Ketua appointment: %v", err)
	}
	if decision.Allowed {
		t.Fatal("delegation must fail after grantor no longer holds Ketua position")
	}
}

func TestDelegationRequiresExplicitConfiguration(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	if _, err := NewServiceWithConfig(f.db, Config{KetuaPositionCode: executive.grantorPosition}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("partial position configuration error=%v, want ErrInvalidConfig", err)
	}
	unconfigured := NewService(f.db)
	decision, err := unconfigured.Authorize(context.Background(), f.userID, f.permissionCode, Scope{Type: ScopePeriod, PeriodID: executive.periodID})
	if err != nil {
		t.Fatalf("Authorize without delegation configuration: %v", err)
	}
	if decision.Allowed {
		t.Fatal("delegation must remain disabled without both configured position codes")
	}
}

func TestDelegatedMiddlewareAddsGrantorAndDelegationToAuditActorLabel(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	protect := RequirePermission(
		fakeSessionAuthenticator{principal: session.Principal{UserID: f.userID}},
		service,
		f.permissionCode,
		func(*http.Request) (Scope, error) {
			return Scope{Type: ScopePeriod, PeriodID: executive.periodID}, nil
		},
	)
	var actorEvent auditlog.Event
	handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actorEvent = auditlog.EventFromContext(r.Context(), "proposal.stage.approved", auditlog.OutcomeSuccess)
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodPost, "/protected", nil)
	request.AddCookie(&http.Cookie{Name: session.CookieName, Value: "opaque-session-token"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("delegated middleware status=%d body=%s", response.Code, response.Body.String())
	}
	if actorEvent.ActorUserID != f.userID || actorEvent.ActorType != auditlog.ActorUser {
		t.Fatalf("audit actor should remain Wakil user: %+v", actorEvent)
	}
	wantLabel := fmt.Sprintf("delegation:%s;acting_for:%s", executive.delegationID, executive.grantorID)
	if actorEvent.ActorLabel != wantLabel {
		t.Fatalf("delegated audit actor label=%q, want %q", actorEvent.ActorLabel, wantLabel)
	}
}




func TestNewDelegationsRequireActiveMatchingGrantPeriod(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()

	var otherPeriodID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, 'Mismatched resource period', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, "azm_"+fmt.Sprintf("%d", time.Now().UnixNano())).Scan(&otherPeriodID); err != nil {
		t.Fatalf("create mismatched resource period: %v", err)
	}

	insert := func(resourcePeriodID, grantPeriodID, createdBy string) error {
		_, err := f.db.ExecContext(ctx, `
			INSERT INTO access.delegations (
				grantor_user_id, delegate_user_id, scope_type, period_id,
				grant_period_id, starts_at, ends_at, created_by, reason
			)
			VALUES ($1::uuid, $2::uuid, 'period', NULLIF($3, '')::uuid,
				NULLIF($4, '')::uuid, clock_timestamp(), clock_timestamp() + INTERVAL '1 hour',
				$5::uuid, 'Grant-period guard integration test')
		`, executive.grantorID, f.userID, resourcePeriodID, grantPeriodID, createdBy)
		return err
	}

	if err := insert(executive.periodID, "", executive.grantorID); err == nil {
		t.Fatal("new delegation without grant_period_id must be rejected")
	}
	if err := insert(otherPeriodID, executive.periodID, executive.grantorID); err == nil {
		t.Fatal("resource period different from grant period must be rejected")
	}
	if err := insert(executive.periodID, executive.periodID, f.userID); err == nil {
		t.Fatal("creator different from original grantor must be rejected")
	}
}

func TestDelegationAmendmentRequiresCanonicalAtomicRevision(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin amendment transaction: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		WITH before_state AS (
			SELECT access.delegation_state_snapshot($1::uuid) AS snapshot
		)
		INSERT INTO access.delegation_events (
			delegation_id, event_type, actor_user_id, grant_period_id,
			revision_number, before_state, after_state, reason
		)
		SELECT $1::uuid, 'amended', $2::uuid, $3::uuid, 2,
			 snapshot,
			 jsonb_set(snapshot, '{reason}', to_jsonb('Approved amended reason'::text), TRUE),
			 'Integration test atomic amendment'
		FROM before_state
	`, executive.delegationID, executive.grantorID, executive.periodID)
	if err != nil {
		t.Fatalf("insert canonical amendment event: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE access.delegations
		SET reason = 'Approved amended reason'
		WHERE id = $1::uuid
	`, executive.delegationID); err != nil {
		t.Fatalf("apply amendment terms: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit atomic amendment: %v", err)
	}

	var reason string
	if err := f.db.QueryRowContext(ctx, `
		SELECT reason FROM access.delegations WHERE id = $1::uuid
	`, executive.delegationID).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason != "Approved amended reason" {
		t.Fatalf("amended reason=%q", reason)
	}
}

func TestDelegationPermissionMembershipCannotChangeWithoutRevision(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()

	if _, err := f.db.ExecContext(ctx, `
		UPDATE access.delegation_permissions
		SET created_at = created_at + INTERVAL '1 second'
		WHERE delegation_id = $1::uuid
	`, executive.delegationID); err == nil {
		t.Fatal("direct permission membership mutation must be rejected")
	}
}

func TestDelegationMutableTermsCannotBeChangedWithoutAtomicRevision(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()

	if _, err := f.db.ExecContext(ctx, `
		UPDATE access.delegations
		SET reason = 'unversioned direct mutation'
		WHERE id = $1::uuid
	`, executive.delegationID); err == nil {
		t.Fatal("direct mutable-term update must be rejected")
	}

	if _, err := f.db.ExecContext(ctx, `
		UPDATE access.delegations
		SET ends_at = ends_at + INTERVAL '1 day'
		WHERE id = $1::uuid
	`, executive.delegationID); err == nil {
		t.Fatal("direct expiry update must be rejected")
	}
}

func TestDelegationCreationWithoutLifecycleEventCannotCommit(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin direct delegation insert: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO access.delegations (
			grantor_user_id, delegate_user_id, scope_type, period_id,
			grant_period_id, starts_at, ends_at, created_by, reason
		)
		VALUES (
			$1::uuid, $2::uuid, 'period', $3::uuid, $3::uuid,
			clock_timestamp(), clock_timestamp() + INTERVAL '1 hour',
			$1::uuid, 'Direct insert without lifecycle event'
		)
	`, executive.grantorID, executive.delegateID, executive.periodID)
	if err != nil {
		t.Fatalf("insert valid delegation row inside transaction: %v", err)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("database must reject a delegation committed without revision 1 creation event")
	}
}

func TestDelegationEventsAreSequentialAndAppendOnly(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	ctx := context.Background()

	insertEvent := func(eventType string, revision int, beforeState, afterState string) error {
		_, err := f.db.ExecContext(ctx, `
			INSERT INTO access.delegation_events (
				delegation_id, event_type, actor_user_id, grant_period_id,
				revision_number, before_state, after_state, reason
			)
			VALUES (
				$1::uuid, $2, $3::uuid, $4::uuid, $5,
				NULLIF($6, '')::jsonb, $7::jsonb, 'Integration test lifecycle event'
			)
		`, executive.delegationID, eventType, executive.grantorID, executive.periodID,
			revision, beforeState, afterState)
		return err
	}

	// setupExecutiveDelegation already wrote revision 1. Attempting another
	// creation event must be rejected as a duplicate.
	if err := insertEvent("created", 1, "", `{"state":"duplicate"}`); err == nil {
		t.Fatal("event ledger must reject a duplicate creation event")
	}
	if err := insertEvent("amended", 3, `{"state":"created"}`, `{"state":"amended"}`); err == nil {
		t.Fatal("event ledger must reject skipped revision numbers")
	}
	if err := insertEvent("amended", 2, `{"state":"created"}`, `{"state":"amended"}`); err == nil {
		t.Fatal("amendment with a forged before-state snapshot must be rejected")
	}
	if err := insertEvent("revoked", 2, `{"state":"caller supplied"}`, `{"state":"caller supplied"}`); err != nil {
		t.Fatalf("insert revocation event with database-derived snapshots: %v", err)
	}
	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(ctx, "SELECT revoked_at FROM access.delegations WHERE id=$1::uuid", executive.delegationID).Scan(&revokedAt); err != nil {
		t.Fatalf("read terminal revocation timestamp: %v", err)
	}
	if !revokedAt.Valid {
		t.Fatal("revocation event must atomically mark the effective delegation revoked")
	}
	if err := insertEvent("amended", 3, `{"state":"revoked"}`, `{"state":"invalid"}`); err == nil {
		t.Fatal("revoked delegation must reject subsequent lifecycle events")
	}

	if _, err := f.db.ExecContext(ctx, "UPDATE access.delegation_events SET reason='tampered' WHERE delegation_id=$1::uuid", executive.delegationID); err == nil {
		t.Fatal("event ledger must reject UPDATE")
	}
	if _, err := f.db.ExecContext(ctx, "DELETE FROM access.delegation_events WHERE delegation_id=$1::uuid", executive.delegationID); err == nil {
		t.Fatal("event ledger must reject DELETE")
	}
	if _, err := f.db.ExecContext(ctx, "TRUNCATE access.delegation_events"); err == nil {
		t.Fatal("event ledger must reject TRUNCATE")
	}
}

func TestGlobalDelegationUsesOriginalGrantPeriodNotResourcePeriod(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopeGlobal, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})

	var otherPeriodID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.periods (period_code, name, starts_on, status)
		VALUES ($1, 'Other resource period', CURRENT_DATE, 'draft')
		RETURNING id::text
	`, "azg_"+fmt.Sprintf("%d", time.Now().UnixNano())).Scan(&otherPeriodID); err != nil {
		t.Fatalf("create other resource period: %v", err)
	}

	decision, err := service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopePeriod, PeriodID: otherPeriodID})
	if err != nil {
		t.Fatalf("authorize global delegation against another resource period: %v", err)
	}
	if !decision.Allowed {
		t.Fatal("global resource scope should use the original active grant period for authority, not the resource period")
	}

	if _, err := f.db.ExecContext(ctx, "UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", executive.periodID); err != nil {
		t.Fatalf("close original grant period: %v", err)
	}
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, Scope{Type: ScopePeriod, PeriodID: otherPeriodID})
	if err != nil {
		t.Fatalf("authorize after original grant period closes: %v", err)
	}
	if decision.Allowed {
		t.Fatal("global delegation must stop authorizing when its original grant period closes")
	}
}

func TestDelegationGrantorIdentityIsImmutableAndTimeWindowIsEnforced(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	scope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}

	if _, err := f.db.ExecContext(ctx, "UPDATE access.delegations SET created_by=$2::uuid WHERE id=$1::uuid", executive.delegationID, f.userID); err == nil {
		t.Fatal("database guard must reject changing the original grantor/creator")
	}
	decision, err := service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("Authorize delegation after rejected creator mutation: %v", err)
	}
	if !decision.Allowed {
		t.Fatal("rejected creator mutation must leave the original delegation effective")
	}

	if _, err := f.db.ExecContext(ctx, `
		UPDATE access.delegations
		SET starts_at = clock_timestamp() - INTERVAL '2 hours',
		    ends_at = clock_timestamp() - INTERVAL '1 hour'
		WHERE id = $1::uuid
	`, executive.delegationID); err == nil {
		t.Fatal("direct time-window mutation must be rejected without an immutable amendment event")
	}
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("Authorize after rejected time-window mutation: %v", err)
	}
	if !decision.Allowed {
		t.Fatal("rejected time-window mutation must leave the original delegation effective")
	}
}


func TestDelegationWithoutExplicitExpiryEndsWhenGrantPeriodCloses(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := auditlog.WithActor(context.Background(), auditlog.Actor{UserID: f.userID, Type: auditlog.ActorUser})
	scope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin no-expiry amendment: %v", err)
	}
	_, err = tx.ExecContext(ctx, `
		WITH before_state AS (
			SELECT access.delegation_state_snapshot($1::uuid) AS snapshot
		)
		INSERT INTO access.delegation_events (
			delegation_id, event_type, actor_user_id, grant_period_id,
			revision_number, before_state, after_state, reason
		)
		SELECT $1::uuid, 'amended', $2::uuid, $3::uuid, 2,
			snapshot, jsonb_set(snapshot, '{ends_at}', 'null'::jsonb, TRUE),
			'No explicit expiry; bounded by grant period'
		FROM before_state
	`, executive.delegationID, executive.grantorID, executive.periodID)
	if err == nil {
		_, err = tx.ExecContext(ctx, "UPDATE access.delegations SET ends_at = NULL WHERE id = $1::uuid", executive.delegationID)
	}
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("write no-expiry amendment: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit no-expiry amendment: %v", err)
	}
	decision, err := service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("authorize delegation without explicit expiry: %v", err)
	}
	if !decision.Allowed || !decision.Delegated {
		t.Fatalf("delegation should remain active while its grant period is active: %+v", decision)
	}

	if _, err := f.db.ExecContext(ctx, "UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", executive.periodID); err != nil {
		t.Fatalf("close original grant period: %v", err)
	}
	decision, err = service.Authorize(ctx, f.userID, f.permissionCode, scope)
	if err != nil {
		t.Fatalf("authorize after grant period closes: %v", err)
	}
	if decision.Allowed {
		t.Fatal("delegation without explicit expiry must stop when its grant period closes")
	}
}

func TestDelegationCannotBeRevokedAfterGrantPeriodIsArchived(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	authorization := configuredDelegationService(t, f, executive)
	service, err := NewDelegationService(f.db, authorization)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}
	ctx := context.Background()

	if _, err := f.db.ExecContext(ctx,
		"UPDATE organization.periods SET status='archived' WHERE id=$1::uuid", executive.periodID); err != nil {
		t.Fatalf("archive delegation grant period: %v", err)
	}
	if err := service.Revoke(ctx, executive.grantorID, executive.delegationID,
		"Ordinary delegation revocation is not permitted after period closure."); !errors.Is(err, ErrDelegationNotActive) {
		t.Fatalf("Revoke after grant-period archival error=%v, want ErrDelegationNotActive", err)
	}

	var revokedAt sql.NullTime
	if err := f.db.QueryRowContext(ctx,
		"SELECT revoked_at FROM access.delegations WHERE id=$1::uuid", executive.delegationID,
	).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("closed-period delegation was revoked at %s", revokedAt.Time)
	}
	var revokedEvents int
	if err := f.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM access.delegation_events WHERE delegation_id=$1::uuid AND event_type='revoked'",
		executive.delegationID,
	).Scan(&revokedEvents); err != nil {
		t.Fatal(err)
	}
	if revokedEvents != 0 {
		t.Fatalf("closed-period delegation has %d revocation events, want 0", revokedEvents)
	}
}


func TestDelegationDefaultDeniesAnonymousGrantorAndOrdinaryActorsAndMalformedScopes(t *testing.T) {
	f := newFixture(t)
	executive := setupExecutiveDelegation(t, f, ScopePeriod, true)
	service := configuredDelegationService(t, f, executive)
	ctx := context.Background()

	var ordinaryUserID string
	if err := f.db.QueryRowContext(ctx, "INSERT INTO identity.users (username, password_hash, status) VALUES ($1, 'integration-test-placeholder', 'active') RETURNING id::text",
		fmt.Sprintf("ordinary_delegation_%d", time.Now().UnixNano())).Scan(&ordinaryUserID); err != nil {
		t.Fatalf("create ordinary user without role assignments: %v", err)
	}
	t.Cleanup(func() {
		_, _ = f.db.ExecContext(context.Background(),
			"UPDATE identity.users SET status='disabled' WHERE id=$1::uuid", ordinaryUserID)
	})

	validScope := Scope{Type: ScopePeriod, PeriodID: executive.periodID}
	divisionID := f.divisionInPeriod(t, executive.periodID)
	tests := []struct {
		name           string
		userID         string
		scope          Scope
		wantReasonCode string
	}{
		{name: "anonymous subject", userID: "", scope: validScope, wantReasonCode: "subject_missing"},
		{name: "grantor cannot consume delegate-only grant", userID: executive.grantorID, scope: validScope, wantReasonCode: "no_matching_active_assignment_or_delegation"},
		{name: "ordinary account without assignments", userID: ordinaryUserID, scope: validScope, wantReasonCode: "no_matching_active_assignment_or_delegation"},
		{name: "period scope missing period ID", userID: ordinaryUserID, scope: Scope{Type: ScopePeriod}, wantReasonCode: "invalid_scope"},
		{name: "period scope with extra division ID", userID: ordinaryUserID, scope: Scope{Type: ScopePeriod, PeriodID: executive.periodID, DivisionID: divisionID}, wantReasonCode: "invalid_scope"},
		{name: "division scope missing division ID", userID: ordinaryUserID, scope: Scope{Type: ScopeDivision, PeriodID: executive.periodID}, wantReasonCode: "invalid_scope"},
		{name: "global scope with period identifier", userID: ordinaryUserID, scope: Scope{Type: ScopeGlobal, PeriodID: executive.periodID}, wantReasonCode: "invalid_scope"},
		{name: "unknown scope type", userID: ordinaryUserID, scope: Scope{Type: ScopeType("cross_period"), PeriodID: executive.periodID}, wantReasonCode: "invalid_scope"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			decision, err := service.evaluate(ctx, f.db, test.userID, f.permissionCode, test.scope)
			if err != nil {
				t.Fatalf("evaluate authorization: %v", err)
			}
			if decision.Allowed {
				t.Fatalf("authorization unexpectedly allowed: %+v", decision)
			}
			if decision.ReasonCode != test.wantReasonCode {
				t.Fatalf("denial reason=%q, want %q", decision.ReasonCode, test.wantReasonCode)
			}
		})
	}
}
