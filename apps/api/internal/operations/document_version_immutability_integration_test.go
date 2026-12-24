package operations

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestSecretariatDocumentVersionHistoryRejectsUpdateAndDelete(t *testing.T) {
	db := openPeriodLockIntegrationDB(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var actorID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO identity.users(username,password_hash,status)
		VALUES($1,'integration-test-only-placeholder','active')
		RETURNING id::text
	`, "document_version_immutable_"+suffix).Scan(&actorID); err != nil {
		t.Fatalf("create document version actor: %v", err)
	}
	periodID := createPeriodLockFixture(t, db, "draft")
	var documentID, versionID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.document_records(period_id,title,category,description,created_by)
		VALUES($1::uuid,'Immutable version fixture','minutes','Append-only metadata fixture',$2::uuid)
		RETURNING id::text
	`, periodID, actorID).Scan(&documentID); err != nil {
		t.Fatalf("create document record: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO operations.document_versions(
			document_id,version_number,file_name,media_type,byte_size,checksum_sha256,metadata_note,recorded_by
		) VALUES($1::uuid,1,'minutes.pdf','application/pdf',1024,$2,'Original metadata',$3::uuid)
		RETURNING id::text
	`, documentID, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", actorID).Scan(&versionID); err != nil {
		t.Fatalf("create immutable document version: %v", err)
	}

	assertRejected := func(query string, args ...any) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("begin mutation attempt: %v", err)
		}
		_, operationErr := tx.ExecContext(ctx, query, args...)
		_ = tx.Rollback()
		if operationErr == nil {
			t.Fatalf("immutable document version mutation unexpectedly succeeded: %s", query)
		}
	}
	assertRejected(`
		UPDATE operations.document_versions SET file_name='rewritten.pdf'
		WHERE id=$1::uuid
	`, versionID)
	assertRejected("DELETE FROM operations.document_versions WHERE id=$1::uuid", versionID)

	var versionCount int
	var fileName, checksum string
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*),MAX(file_name),MAX(checksum_sha256)
		FROM operations.document_versions WHERE id=$1::uuid
	`, versionID).Scan(&versionCount, &fileName, &checksum); err != nil {
		t.Fatalf("read immutable document version after rejected mutations: %v", err)
	}
	if versionCount != 1 || fileName != "minutes.pdf" ||
		checksum != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("document version after rejected mutations count=%d file=%q checksum=%q", versionCount, fileName, checksum)
	}
}
