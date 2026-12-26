package operations

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
)

// hasActivePeriodMembership requires both the period membership and the
// canonical member record to be active before a member can receive new
// operational responsibility. Both lifecycle states and the membership's
// effective date window must be current; a status flag alone is insufficient.
type operationsQueryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func hasActivePeriodMembership(ctx context.Context, q operationsQueryRower, membershipID, periodID string) (bool, error) {
	var active bool
	err := q.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM organization.memberships ms
			JOIN organization.members m ON m.id=ms.member_id
			WHERE ms.id=$1::uuid
			  AND ms.period_id=$2::uuid
			  AND ms.status='active'
			  AND m.status='active'
			  AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
			  AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)
		)
	`, membershipID, periodID).Scan(&active)
	return active, err
}

type operationsQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type eligibleProkerMember struct {
	MembershipID string `json:"membership_id"`
	FullName string `json:"full_name"`
}

// listEligibleProkerMembers is the shared candidate query for every Operations
// assignment picker. Keep it aligned with hasActivePeriodMembership so the UI
// never offers a membership that the write path will reject.
func eligibleMembersListPagination(r *http.Request) (limit, offset int, ok bool) {
	limit, offset = 100, 0
	query := r.URL.Query()
	if len(query["limit"]) > 1 || len(query["offset"]) > 1 {
		return 0, 0, false
	}
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 { return 0, 0, false }
		limit = parsed
	}
	if raw := query.Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 10000 { return 0, 0, false }
		offset = parsed
	}
	return limit, offset, true
}

// listEligibleProkerMembers is the shared candidate query for every Operations
// assignment picker. Keep it aligned with hasActivePeriodMembership so the UI
// never offers a membership that the write path will reject.
func listEligibleProkerMembers(ctx context.Context, q operationsQueryer, periodID string, limit, offset int) ([]eligibleProkerMember, bool, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT ms.id::text,m.full_name
		FROM organization.memberships ms
		JOIN organization.members m ON m.id=ms.member_id
		WHERE ms.period_id=$1::uuid
		  AND ms.status='active'
		  AND m.status='active'
		  AND (ms.starts_on IS NULL OR ms.starts_on<=CURRENT_DATE)
		  AND (ms.ends_on IS NULL OR ms.ends_on>=CURRENT_DATE)
		ORDER BY m.full_name,ms.id
		LIMIT $2 OFFSET $3
	`, periodID, limit+1, offset)
	if err != nil { return nil, false, err }
	defer rows.Close()
	items := make([]eligibleProkerMember, 0, limit+1)
	for rows.Next() {
		var item eligibleProkerMember
		if err := rows.Scan(&item.MembershipID, &item.FullName); err != nil { return nil, false, err }
		items = append(items, item)
	}
	if err := rows.Err(); err != nil { return nil, false, err }
	hasMore := len(items) > limit
	if hasMore { items = items[:limit] }
	return items, hasMore, nil
}
