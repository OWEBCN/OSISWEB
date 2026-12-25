package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

type correspondenceHTTPIntegrationSession struct {
	userID string
}

func (s correspondenceHTTPIntegrationSession) Authenticate(_ context.Context, token string) (session.Principal, error) {
	if token != "secretariat-correspondence-integration-session" || s.userID == "" {
		return session.Principal{}, session.ErrUnauthenticated
	}
	return session.Principal{UserID: s.userID}, nil
}

func TestSecretariatCorrespondenceHTTPHistoryEnforcesPeriodScopeAndAudit(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	createUser := func(prefix string) string {
		t.Helper()
		var userID string
		if err := db.QueryRowContext(ctx, `
			INSERT INTO identity.users(username,password_hash,status)
			VALUES($1,'integration-test-only-placeholder','active')
			RETURNING id::text
		`, prefix+"_"+suffix).Scan(&userID); err != nil {
			t.Fatalf("create %s user: %v", prefix, err)
		}
		return userID
	}
	ownerID := createUser("secretariat_correspondence_owner")
	otherPeriodUserID := createUser("secretariat_correspondence_other_period")
	periodID := createPeriodLockFixture(t, db, "draft")
	unrelatedPeriodID := createPeriodLockFixture(t, db, "draft")

	var roleID, readPermissionID, managePermissionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO access.roles(role_code,name)
		VALUES($1,'Secretariat correspondence HTTP integration role')
		RETURNING id::text
	`, "corr_http_"+suffix).Scan(&roleID); err != nil {
		t.Fatalf("create test role: %v", err)
	}
	for code, target := range map[string]*string{
		"secretariat.correspondence.read":   &readPermissionID,
		"secretariat.correspondence.manage": &managePermissionID,
	} {
		if err := db.QueryRowContext(ctx, `
			SELECT id::text FROM access.permissions WHERE permission_code=$1
		`, code).Scan(target); err != nil {
			t.Fatalf("resolve %s permission: %v", code, err)
		}
	}
	if err := archivePeriodFixture(ctx, db, periodID); err != nil {
		t.Fatalf("archive correspondence test period: %v", err)
	}
	afterArchive := call(ownerID, true, http.MethodPost, periodPath,
		`{"direction":"incoming","subject":"Post-close attempt","counterparty_name":"External sender"}`)
	if afterArchive.Code != http.StatusConflict {
		t.Fatalf("create correspondence after archival status=%d body=%s, want 409", afterArchive.Code, afterArchive.Body.String())
	}
	var finalRecords int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.correspondence_records WHERE period_id=$1::uuid
	`, periodID).Scan(&finalRecords); err != nil {
		t.Fatalf("count records after archived write denial: %v", err)
	}
	if finalRecords != 206 {
		t.Fatalf("correspondence records after archived write denial=%d, want 206 existing pagination fixtures with no extra archived write", finalRecords)
	}
}
