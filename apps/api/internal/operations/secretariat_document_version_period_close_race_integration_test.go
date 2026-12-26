package operations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	
	"github.com/OWEBCN/OSISWEB/apps/api/internal/session"
)

func TestSecretariatDocumentVersionCreationWaitsForPeriodCloseAndIsRejected(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	db.SetMaxOpenConns(5)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	periodID := createPeriodLockFixture(t, db, "draft")
	actorID := createSecretariatCloseRaceActor(t, db, ctx, "secretariat_document_version_close_race")
	var documentID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.document_records(period_id,title,category,description,created_by)
		VALUES($1::uuid,'Version close-race fixture','minutes','Existing parent record',$2::uuid)
		RETURNING id::text
	`, periodID, actorID).Scan(&documentID); err != nil {
		t.Fatalf("create document fixture: %v", err)
	}
	mux := newSecretariatCloseRaceHandler(t, db, ctx, periodID, actorID,
		"secretariat.documents.manage", "secretariat_document_version_close_race")

	closer, err := db.BeginTx(ctx, nil)
	if err != nil { t.Fatal(err) }
	defer func() { _ = closer.Rollback() }()
	var status string
	if err := closer.QueryRowContext(ctx, `SELECT status FROM organization.periods WHERE id=$1::uuid FOR UPDATE`, periodID).Scan(&status); err != nil {
		t.Fatalf("lock period: %v", err)
	}
	if status != "draft" { t.Fatalf("period status=%q, want draft", status) }

	path := "/api/v1/operations/periods/" + periodID + "/documents/" + documentID + "/versions"
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"file_name":"minutes-v1.pdf","media_type":"application/pdf","byte_size":2048,"checksum_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","metadata_note":"Must not persist after archival"}`)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: session.CookieName, Value: "secretariat-close-race-session"})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		result <- w
	}()

	waitForSecretariatPeriodLock(t, db)
	if err := archivePeriodFixtureTx(ctx, closer, periodID); err != nil { t.Fatalf("archive period: %v", err) }
	if err := closer.Commit(); err != nil { t.Fatalf("commit archive: %v", err) }
	select {
	case w := <-result:
		if w.Code != http.StatusConflict { t.Fatalf("document version create status=%d body=%s; want 409", w.Code, w.Body.String()) }
	case <-time.After(5*time.Second):
		t.Fatal("document version create did not resume")
	}

	var versions, audits int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM operations.document_versions
		WHERE document_id=$1::uuid AND file_name='minutes-v1.pdf'
	`, documentID).Scan(&versions); err != nil { t.Fatal(err) }
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit.events
		WHERE actor_user_id=$1::uuid AND action='secretariat.document_version.recorded'
	`, actorID).Scan(&audits); err != nil { t.Fatal(err) }
	if versions != 0 || audits != 0 {
		t.Fatalf("document version close race left side effects: versions=%d audits=%d", versions, audits)
	}
}
