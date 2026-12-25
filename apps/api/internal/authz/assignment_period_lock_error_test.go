package authz

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestAssignmentPeriodLockMapsSerializationConflict(t *testing.T) {
	var pgErr *pgconn.PgError
	err := error(&pgconn.PgError{Code: "40001"})
	if !errors.As(err, &pgErr) || pgErr.Code != "40001" {
		t.Fatal("fixture must represent PostgreSQL serialization failure")
	}
	// The period-lock helper translates this SQLSTATE into the domain conflict
	// consumed by writeAssignmentServiceError as HTTP 409.
	mapped := assignmentPeriodSerializationError(err)
	if !errors.Is(mapped, ErrAssignmentPeriodUnavailable) {
		t.Fatalf("mapped error = %v, want ErrAssignmentPeriodUnavailable", mapped)
	}
	rec := httptest.NewRecorder()
	writeAssignmentServiceError(rec, mapped)
	if rec.Code != http.StatusConflict {
		t.Fatalf("HTTP status = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestAssignmentPeriodLockPreservesUnexpectedDatabaseErrors(t *testing.T) {
	cause := errors.New("database unavailable")
	mapped := assignmentPeriodSerializationError(cause)
	if !errors.Is(mapped, cause) {
		t.Fatalf("mapped error = %v, want wrapped original error", mapped)
	}
}
