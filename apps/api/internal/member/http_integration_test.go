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
	if err := archivePeriodFixture(ctx, db, archivedPeriodID); err != nil {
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
