package operations

import (
	"context"
	"database/sql"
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
