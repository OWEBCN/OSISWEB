package member

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestWriteMemberPeriodLockErrorMapsSerializationConflict(t *testing.T) {
	rec := httptest.NewRecorder()
	writeMemberPeriodLockError(rec, &pgconn.PgError{Code: "40001"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestWriteMemberPeriodLockErrorKeepsUnexpectedDatabaseErrorsUnavailable(t *testing.T) {
	rec := httptest.NewRecorder()
	writeMemberPeriodLockError(rec, errors.New("database unavailable"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}
