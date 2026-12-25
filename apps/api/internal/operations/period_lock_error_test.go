package operations

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteWritablePeriodLockErrorMapsLifecycleOutcomes(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "missing period", err: errWritablePeriodNotFound, wantStatus: http.StatusNotFound},
		{name: "archived period", err: errWritablePeriodArchived, wantStatus: http.StatusConflict},
		{name: "concurrent close serialization", err: &pgconn.PgError{Code: "40001"}, wantStatus: http.StatusConflict},
		{name: "database failure", err: errors.New("database unavailable"), wantStatus: http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			if !writeWritablePeriodLockError(recorder, test.err) {
				t.Fatal("period lock error was not handled")
			}
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantStatus)
			}
			if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if got := recorder.Header().Get("Pragma"); got != "no-cache" {
				t.Fatalf("Pragma = %q, want no-cache", got)
			}
		})
	}
}
