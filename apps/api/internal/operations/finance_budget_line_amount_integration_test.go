package operations

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type budgetLineBoundarySession struct{ userID string }

func (s budgetLineBoundarySession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "finance-budget-line-boundary-session" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestBudgetLineHTTPRejectsNonPositiveAmountsAndInvalidSortOrder(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "budget_line_boundary_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create budget-line actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")

	var planID, revisionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_plans(period_id,scope_type,plan_key,title,created_by)
		VALUES($1::uuid,'organization',$2,'Budget line boundary fixture',$3::uuid)
		RETURNING id::text
	`, periodID, "budget_line_boundary_"+suffix, actorID).Scan(&planID); err != nil {
		t.Fatalf("create budget plan: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO finance.budget_revisions(budget_plan_id,period_id,revision_number,currency_code,created_by)
		VALUES($1::uuid,$2::uuid,1,'IDR',$3::uuid)
		RETURNING id::text
	`, planID, periodID, actorID).Scan(&revisionID); err != nil {
		t.Fatalf("create draft budget revision: %v", err)
	}

	var roleID, permissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Budget line boundary test role')
		RETURNING id::text
	`, "budget_line_boundary_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT id::text FROM access.permissions WHERE permission_code='finance.budget.manage'
	`).Scan(&permissionID); err != nil {
		t.Fatalf("resolve budget manage permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.role_permissions(role_id,permission_id) VALUES($1::uuid,$2::uuid)
	`, roleID, permissionID); err != nil {
		t.Fatalf("grant test budget permission: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO access.user_role_assignments(user_id,role_id,scope_type,period_id)
		VALUES($1::uuid,$2::uuid,'period',$3::uuid)
	`, actorID, roleID, periodID); err != nil {
		t.Fatalf("assign budget permission: %v", err)
	}

	handler, err := NewHandler(
		db,
		budgetLineBoundarySession{userID: actorID},
		authz.NewService(db),
		func(next http.Handler) http.Handler { return next },
	)
	if err != nil {
		t.Fatalf("create operations handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	path := "/api/v1/operations/periods/" + periodID +
		"/budget-revisions/" + revisionID + "/lines"
	call := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		request.AddCookie(&http.Cookie{
			Name: session.CookieName, Value: "finance-budget-line-boundary-session",
		})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	invalid := []struct {
		name string
		body string
	}{
		{name: "zero amount", body: `{"line_key":"zero","category_code":"facility","description":"Invalid zero amount","planned_amount":0,"sort_order":0}`},
		{name: "negative amount", body: `{"line_key":"negative","category_code":"facility","description":"Invalid negative amount","planned_amount":-1,"sort_order":0}`},
		{name: "negative sort order", body: `{"line_key":"negative-order","category_code":"facility","description":"Invalid sort order","planned_amount":1,"sort_order":-1}`},
		{name: "sort order above maximum", body: `{"line_key":"large-order","category_code":"facility","description":"Invalid sort order","planned_amount":1,"sort_order":1000001}`},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			response := call(tc.body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("invalid budget line status=%d body=%s, want 400", response.Code, response.Body.String())
			}
		})
	}

	var linesBefore, eventsBefore, auditBefore int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.budget_lines WHERE budget_revision_id=$1::uuid", revisionID).Scan(&linesBefore); err != nil {
		t.Fatalf("count budget lines after invalid requests: %v", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.budget_events WHERE budget_plan_id=$1::uuid", planID).Scan(&eventsBefore); err != nil {
		t.Fatalf("count budget events after invalid requests: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.budget.line_created'
	`, actorID).Scan(&auditBefore); err != nil {
		t.Fatalf("count budget audit after invalid requests: %v", err)
	}
	if linesBefore != 0 || eventsBefore != 0 || auditBefore != 0 {
		t.Fatalf("invalid requests left side effects: lines=%d events=%d audit=%d, want all zero",
			linesBefore, eventsBefore, auditBefore)
	}

	valid := call(`{"line_key":"valid","category_code":"facility","description":"Minimum positive amount","planned_amount":1,"sort_order":0}`)
	if valid.Code != http.StatusCreated {
		t.Fatalf("valid minimum amount status=%d body=%s, want 201", valid.Code, valid.Body.String())
	}
	maximum := call(`{"line_key":"maximum","category_code":"facility","description":"Maximum BIGINT amount","planned_amount":"9223372036854775807","sort_order":1}`)
	if maximum.Code != http.StatusCreated {
		t.Fatalf("maximum BIGINT string amount status=%d body=%s, want 201", maximum.Code, maximum.Body.String())
	}
	if got := valid.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("budget line create Cache-Control=%q, want no-store", got)
	}
	var lineCount, eventCount, auditCount int
	var amount int64
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),COALESCE(MAX(planned_amount),0)
		FROM finance.budget_lines WHERE budget_revision_id=$1::uuid
	`, revisionID).Scan(&lineCount, &amount); err != nil {
		t.Fatalf("read created budget line: %v", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM finance.budget_events WHERE budget_plan_id=$1::uuid", planID).Scan(&eventCount); err != nil {
		t.Fatalf("count successful budget event: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='finance.budget.line_created'
	`, actorID).Scan(&auditCount); err != nil {
		t.Fatalf("count successful budget audit: %v", err)
	}
	if lineCount != 2 || amount != 9223372036854775807 || eventCount != 2 || auditCount != 2 {
		t.Fatalf("valid requests persisted line=%d max_amount=%d event=%d audit=%d, want 2/MAX_INT64/2/2", lineCount, amount, eventCount, auditCount)
	}
}
