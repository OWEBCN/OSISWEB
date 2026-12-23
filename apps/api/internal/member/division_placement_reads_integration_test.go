package member

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestDivisionPlacementReadsRespectEffectiveMembershipAndAppointmentDates(t *testing.T) {
	f := newMemberHTTPFixture(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	var membershipID, divisionID, currentPositionID, futurePositionID, expiredPositionID string
	if err := f.db.QueryRowContext(ctx, `
		SELECT id::text FROM organization.memberships
		WHERE member_id=$1::uuid AND period_id=$2::uuid AND status='active'
	`, f.targetID, f.periodID).Scan(&membershipID); err != nil {
		t.Fatalf("resolve current target membership: %v", err)
	}
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.divisions(period_id,division_code,name,status)
		VALUES($1::uuid,$2,$3,'active') RETURNING id::text
	`, f.periodID, "placement_"+suffix, "Placement boundary "+suffix).Scan(&divisionID); err != nil {
		t.Fatalf("create placement division: %v", err)
	}
	for _, item := range []struct {
		code string
		name string
		dest *string
	}{
		{code: "current_"+suffix, name: "Current appointment", dest: &currentPositionID},
		{code: "future_"+suffix, name: "Future appointment", dest: &futurePositionID},
		{code: "expired_"+suffix, name: "Expired appointment", dest: &expiredPositionID},
	} {
		if err := f.db.QueryRowContext(ctx, `
			INSERT INTO organization.positions(period_id,position_code,name,status)
			VALUES($1::uuid,$2,$3,'active') RETURNING id::text
		`, f.periodID, item.code, item.name).Scan(item.dest); err != nil {
			t.Fatalf("create %s position: %v", item.code, err)
		}
	}
	for _, appointment := range []struct {
		positionID string
		startSQL string
		endSQL string
	}{
		{positionID: currentPositionID, startSQL: "CURRENT_DATE", endSQL: "CURRENT_DATE"},
		{positionID: futurePositionID, startSQL: "CURRENT_DATE+1", endSQL: "NULL"},
		{positionID: expiredPositionID, startSQL: "CURRENT_DATE-10", endSQL: "CURRENT_DATE-1"},
	} {
		query := fmt.Sprintf(`
			INSERT INTO organization.member_appointments(
				membership_id,period_id,division_id,position_id,status,starts_on,ends_on
			) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'active',%s,%s)
		`, appointment.startSQL, appointment.endSQL)
		if _, err := f.db.ExecContext(ctx, query, membershipID, f.periodID, divisionID, appointment.positionID); err != nil {
			t.Fatalf("create appointment boundary fixture: %v", err)
		}
	}

	options := f.request(t, f.ketuaID, "/api/v1/organization/members/"+f.targetID+"/division-placement")
	if options.Code != http.StatusOK {
		t.Fatalf("current member placement options status=%d body=%s", options.Code, options.Body.String())
	}
	var result divisionPlacementOptionsResponse
	if err := json.Unmarshal(options.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode current member placement options: %v", err)
	}
	if len(result.Appointments) != 1 || result.Appointments[0].Position != "Current appointment" {
		t.Fatalf("appointments at effective-date boundary = %#v, want only the same-day appointment", result.Appointments)
	}

	futureCode := "FutureBoundary" + suffix
	var futureMemberID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.members(member_number,full_name,status)
		VALUES($1,$1,'active') RETURNING id::text
	`, futureCode).Scan(&futureMemberID); err != nil {
		t.Fatalf("create future member: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO organization.memberships(member_id,period_id,status,starts_on)
		VALUES($1::uuid,$2::uuid,'active',CURRENT_DATE+1)
	`, futureMemberID, f.periodID); err != nil {
		t.Fatalf("create future membership: %v", err)
	}

	expiredCode := "ExpiredBoundary" + suffix
	var expiredMemberID string
	if err := f.db.QueryRowContext(ctx, `
		INSERT INTO organization.members(member_number,full_name,status)
		VALUES($1,$1,'active') RETURNING id::text
	`, expiredCode).Scan(&expiredMemberID); err != nil {
		t.Fatalf("create expired member: %v", err)
	}
	if _, err := f.db.ExecContext(ctx, `
		INSERT INTO organization.memberships(member_id,period_id,status,starts_on,ends_on)
		VALUES($1::uuid,$2::uuid,'active',CURRENT_DATE-10,CURRENT_DATE-1)
	`, expiredMemberID, f.periodID); err != nil {
		t.Fatalf("create expired membership: %v", err)
	}

	for _, code := range []string{futureCode, expiredCode} {
		search := f.request(t, f.ketuaID, "/api/v1/organization/division-placement/member-search?q="+code)
		if search.Code != http.StatusOK {
			t.Fatalf("search %q status=%d body=%s", code, search.Code, search.Body.String())
		}
		var response divisionPlacementMemberSearchResponse
		if err := json.Unmarshal(search.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode search %q: %v", code, err)
		}
		if len(response.Items) != 0 {
			t.Fatalf("search %q returned ineligible memberships: %#v", code, response.Items)
		}
	}

	for _, memberID := range []string{futureMemberID, expiredMemberID, f.expiredID} {
		response := f.request(t, f.ketuaID, "/api/v1/organization/members/"+memberID+"/division-placement")
		if response.Code != http.StatusNotFound {
			t.Fatalf("ineligible member %s placement options status=%d body=%s, want 404", memberID, response.Code, response.Body.String())
		}
	}
}
