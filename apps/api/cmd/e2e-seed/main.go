package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/database"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/password"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e fixture setup failed:", err)
		os.Exit(1)
	}
}

func run() error {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	plainPassword := os.Getenv("E2E_TEST_PASSWORD")
	usernames := []string{
		strings.TrimSpace(os.Getenv("E2E_TEST_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_MFA_TEST_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_PASSWORD_CHANGE_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_ADMIN_RECOVERY_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_PEMBINA_REVIEW_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_MFA_RESET_TARGET_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_LOGIN_TEST_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_OPERATIONS_SUBMITTER_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_OPERATIONS_REVIEWER_USERNAME")),
		strings.TrimSpace(os.Getenv("E2E_OPERATIONS_APPROVER_USERNAME")),
	}
	if databaseURL == "" || plainPassword == "" {
		return errors.New("DATABASE_URL and E2E_TEST_PASSWORD are required")
	}
	for _, username := range usernames {
		if username == "" {
			return errors.New("all ten E2E usernames are required")
		}
	}
	seen := make(map[string]struct{}, len(usernames))
	for _, username := range usernames {
		if _, exists := seen[username]; exists {
			return errors.New("all real API browser test accounts must be distinct")
		}
		seen[username] = struct{}{}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to test database: %w", err)
	}
	defer db.Close()

	var databaseName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		return fmt.Errorf("verify test database: %w", err)
	}
	if !strings.HasSuffix(databaseName, "_test") {
		return fmt.Errorf("refusing to seed database %q: test database name must end in _test", databaseName)
	}

	hash, err := password.Hash(plainPassword)
	if err != nil {
		return fmt.Errorf("hash test password: %w", err)
	}
	for index, username := range usernames {
		var userID string
		err = db.QueryRowContext(ctx, `
			INSERT INTO identity.users (username, password_hash, status)
			VALUES ($1, $2, 'active')
			ON CONFLICT (username) DO UPDATE
			SET password_hash = EXCLUDED.password_hash,
			    status = 'active',
			    must_change_password = FALSE,
			    updated_at = clock_timestamp()
			RETURNING id::text
		`, username, hash).Scan(&userID)
		if err != nil {
			return fmt.Errorf("create isolated browser test account: %w", err)
		}

		// Only the three dedicated recovery actors receive privileged roles.
		// The standalone login account at index 6 must remain a regular user.
		if index >= 3 && index <= 5 {
			roleCode := "admin"
			if index == 4 {
				roleCode = "pembina"
			}
			_, err = db.ExecContext(ctx, `
				INSERT INTO access.user_role_assignments (user_id, role_id, scope_type, reason)
				SELECT $1::uuid, role.id, 'global', 'Isolated role fixture for ephemeral browser E2E'
				FROM access.roles AS role
				WHERE role.role_code = $2
				  AND NOT EXISTS (
				    SELECT 1 FROM access.user_role_assignments AS assignment
				    WHERE assignment.user_id = $1::uuid
				      AND assignment.role_id = role.id
				      AND assignment.scope_type = 'global'
				      AND assignment.revoked_at IS NULL
				  )
			`, userID, roleCode)
			if err != nil {
				return fmt.Errorf("assign isolated %s test role: %w", roleCode, err)
			}
		}
	}
	// Persist a real Proker so project-scope authorization tests cannot pass
	// merely because the requested project ID does not exist.
	var ordinaryUserID string
	if err := db.QueryRowContext(ctx, "SELECT id::text FROM identity.users WHERE username=$1", usernames[6]).Scan(&ordinaryUserID); err != nil {
		return fmt.Errorf("resolve ordinary E2E account: %w", err)
	}
	var activePeriodID string
	err = db.QueryRowContext(ctx, "SELECT id::text FROM organization.periods WHERE status='active'").Scan(&activePeriodID)
	if errors.Is(err, sql.ErrNoRows) {
		err = db.QueryRowContext(ctx, "INSERT INTO organization.periods(period_code,name,starts_on,status) VALUES('E2E-OPERATIONS','Ephemeral Operational E2E',CURRENT_DATE,'active') RETURNING id::text").Scan(&activePeriodID)
	}
	if err != nil {
		return fmt.Errorf("prepare active period for operational E2E: %w", err)
	}
	// Three separate test-only actors model the submitter, administrative
	// reviewer, and final approver. Grants are period-scoped and exist only
	// in the disposable *_test database.
	workflowActors := []struct {
		userIndex int
		roleCode string
		name string
		permissions []string
	}{
		{7, "e2e_proker_submitter", "E2E Proker Submitter", []string{"proker.create", "proker.submit", "proker.amend", "proker.read", "finance.report.read", "finance.report.prepare", "finance.budget.read", "finance.cashbook.read"}},
		{8, "e2e_proker_reviewer", "E2E Proker Administrative Reviewer", []string{"proker.admin_review", "proker.read", "finance.report.read", "finance.report.review"}},
		{9, "e2e_proker_approver", "E2E Proker Final Approver", []string{"proker.approve", "proker.amend", "proker.read", "task.manage", "task.read", "milestone.manage", "milestone.read", "activity.manage", "activity.read", "issue.manage", "committee.manage", "proker.manage_roles", "proker.checklist.read", "proker.checklist.manage", "finance.cashbook.read", "finance.report.read", "finance.report.approve", "finance.cashbook.post", "finance.cashbook.adjust", "finance.budget.read", "finance.fund_request.read", "finance.fund_request.create", "organization.period.close", "secretariat.correspondence.read", "secretariat.correspondence.manage", "secretariat.documents.read", "secretariat.documents.manage", "member.read"}},
	}
	for _, actor := range workflowActors {
		var actorUserID string
		if err := db.QueryRowContext(ctx, "SELECT id::text FROM identity.users WHERE username=$1", usernames[actor.userIndex]).Scan(&actorUserID); err != nil {
			return fmt.Errorf("resolve %s account: %w", actor.roleCode, err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.roles(role_code,name,description,is_system)
			VALUES($1,$2,'Test-only role in disposable E2E database.',FALSE)
			ON CONFLICT(role_code) DO UPDATE SET name=EXCLUDED.name,description=EXCLUDED.description
		`, actor.roleCode, actor.name); err != nil {
			return fmt.Errorf("prepare %s role: %w", actor.roleCode, err)
		}
		for _, permissionCode := range actor.permissions {
			if _, err := db.ExecContext(ctx, `
				INSERT INTO access.role_permissions(role_id,permission_id)
				SELECT role.id, permission.id
				FROM access.roles role
				CROSS JOIN access.permissions permission
				WHERE role.role_code=$1 AND permission.permission_code=$2
				ON CONFLICT DO NOTHING
			`, actor.roleCode, permissionCode); err != nil {
				return fmt.Errorf("grant %s permission %s: %w", actor.roleCode, permissionCode, err)
			}
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id,reason)
			SELECT $1::uuid,role.id,'period',$2::uuid,'Test-only scoped grant for disposable Operational Core E2E'
			FROM access.roles role WHERE role.role_code=$3
			  AND NOT EXISTS (
			    SELECT 1 FROM access.user_role_assignments assignment
			    WHERE assignment.user_id=$1::uuid AND assignment.role_id=role.id
			      AND assignment.scope_type='period' AND assignment.period_id=$2::uuid
			      AND assignment.revoked_at IS NULL
			  )
		`, actorUserID, activePeriodID, actor.roleCode); err != nil {
			return fmt.Errorf("assign %s role: %w", actor.roleCode, err)
		}
	}
	// Attach the final approver to one synthetic active member/membership so
	// committee and project-role E2E exercise real same-period membership checks.
	var approverUserID string
	if err := db.QueryRowContext(ctx, "SELECT id::text FROM identity.users WHERE username=$1", usernames[9]).Scan(&approverUserID); err != nil {
		return fmt.Errorf("resolve operational approver member account: %w", err)
	}
	// A disposable ledger row with spreadsheet-formula-like codes exercises
	// the report CSV export's formula-injection neutralization in Browser E2E.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO finance.cashbook_transactions(
			period_id,transaction_type,direction,amount,currency_code,account_code,
			category_code,description,occurred_at,idempotency_key,created_by
		) VALUES($1::uuid,'income','in',123,'IDR','=1+1','@SUM(1,1)',
		         'E2E CSV escaping fixture',CURRENT_TIMESTAMP,'e2e-cashbook-report-fixture',$2::uuid)
		ON CONFLICT (period_id,idempotency_key) DO NOTHING
	`, activePeriodID, approverUserID); err != nil {
		return fmt.Errorf("seed cashbook report CSV fixture: %w", err)
	}
	var memberID sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT member_id::text FROM identity.users WHERE id=$1::uuid", approverUserID).Scan(&memberID); err != nil {
		return fmt.Errorf("resolve operational approver member link: %w", err)
	}
	if !memberID.Valid {
		var createdMemberID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO organization.members(member_number,full_name,status,joined_at)
			VALUES('E2E-OPS-MEMBER','E2E Operational Test Member','active',CURRENT_DATE)
			RETURNING id::text
		`).Scan(&createdMemberID); err != nil {
			return fmt.Errorf("create synthetic operational member: %w", err)
		}
		if _, err := db.ExecContext(ctx, "UPDATE identity.users SET member_id=$2::uuid WHERE id=$1::uuid", approverUserID, createdMemberID); err != nil {
			return fmt.Errorf("link operational approver to synthetic member: %w", err)
		}
		memberID.String = createdMemberID
		memberID.Valid = true
	}
	if _, err := db.ExecContext(ctx, "UPDATE organization.members SET status='active' WHERE id=$1::uuid", memberID.String); err != nil {
		return fmt.Errorf("activate synthetic operational member: %w", err)
	}
	var operationalMembershipID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO organization.memberships(member_id,period_id,status,starts_on)
		VALUES($1::uuid,$2::uuid,'active',CURRENT_DATE)
		ON CONFLICT(member_id,period_id) DO UPDATE
		SET status='active',starts_on=COALESCE(organization.memberships.starts_on,EXCLUDED.starts_on),ends_on=NULL,updated_at=CURRENT_TIMESTAMP
		RETURNING id::text
	`, memberID.String, activePeriodID).Scan(&operationalMembershipID); err != nil {
		return fmt.Errorf("create synthetic operational membership: %w", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO operations.prokers(id,period_id,code,title,purpose,description,status,created_by)
		VALUES('77777777-7777-4777-8777-777777777777'::uuid,$1::uuid,
		       'E2E-OPS-DEFAULT-DENY','Operational E2E authorization fixture',
		       'Synthetic project for real API authorization regression tests.',
		       'Ephemeral fixture only; no production records or grants.',
		       'draft',$2::uuid)
		ON CONFLICT (id) DO UPDATE
		SET period_id=EXCLUDED.period_id, code=EXCLUDED.code, title=EXCLUDED.title,
		    purpose=EXCLUDED.purpose, description=EXCLUDED.description,
		    status='draft', updated_at=CURRENT_TIMESTAMP
	`, activePeriodID, ordinaryUserID); err != nil {
		return fmt.Errorf("prepare synthetic Operational Core Proker: %w", err)
	}
	fmt.Println("isolated browser accounts, separate test-only workflow actors, one active synthetic member, and default-deny Proker fixture prepared")
	return nil
}
