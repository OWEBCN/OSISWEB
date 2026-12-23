package auditlog

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
)

type fakeResult struct{}

func (fakeResult) LastInsertId() (int64, error) { return 1, nil }
func (fakeResult) RowsAffected() (int64, error) { return 1, nil }

type fakeDB struct {
	calls int
	query string
	args  []any
	err   error
}

func (f *fakeDB) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	f.calls++
	f.query = query
	f.args = args
	if f.err != nil {
		return nil, f.err
	}
	return fakeResult{}, nil
}

func TestWriterWritesValidEvent(t *testing.T) {
	db := &fakeDB{}
	writer := NewWriter(db)

	err := writer.Write(context.Background(), Event{
		ActorType: ActorSystem,
		Action:    "integration_test.writer",
		Outcome:   OutcomeSuccess,
		RequestID: "writer-unit-test",
	})
	if err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if db.calls != 1 {
		t.Fatalf("expected one database call, got %d", db.calls)
	}
	if !strings.Contains(db.query, "INSERT INTO audit.events") {
		t.Fatalf("unexpected query: %s", db.query)
	}
	if len(db.args) != 11 {
		t.Fatalf("expected 11 query arguments, got %d", len(db.args))
	}
}

func TestWriterNormalizesWhitespaceOnlyOptionalFields(t *testing.T) {
	db := &fakeDB{}
	writer := NewWriter(db)

	err := writer.Write(context.Background(), Event{
		ActorUserID: "   ",
		ActorType:   ActorSystem,
		Action:      " system.run ",
		EntityType:  "   ",
		EntityID:    "   ",
		Outcome:     OutcomeSuccess,
		IPAddress:   "   ",
		RequestID:   "   ",
		UserAgent:   "   ",
	})
	if err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if !strings.Contains(db.query, "BTRIM(") {
		t.Fatal("expected SQL to normalize whitespace-only optional values")
	}
}

func TestWriterRejectsInvalidEventsBeforeDatabaseCall(t *testing.T) {
	tests := []struct {
		name  string
		event Event
	}{
		{
			name: "user actor without user ID",
			event: Event{
				ActorType: ActorUser,
				Action:    "user.login",
				Outcome:   OutcomeSuccess,
			},
		},
		{
			name: "system actor with user ID",
			event: Event{
				ActorUserID: "00000000-0000-4000-8000-000000000001",
				ActorType:   ActorSystem,
				Action:      "system.run",
				Outcome:     OutcomeSuccess,
			},
		},
		{
			name: "unknown actor",
			event: Event{
				ActorType: "robot",
				Action:    "system.run",
				Outcome:   OutcomeSuccess,
			},
		},
		{
			name: "missing action",
			event: Event{
				ActorType: ActorSystem,
				Outcome:   OutcomeSuccess,
			},
		},
		{
			name: "entity fields not paired",
			event: Event{
				ActorType:  ActorSystem,
				Action:     "entity.read",
				EntityType: "proposal",
				Outcome:    OutcomeSuccess,
			},
		},
		{
			name: "unknown outcome",
			event: Event{
				ActorType: ActorSystem,
				Action:    "system.run",
				Outcome:   "unknown",
			},
		},
		{
			name: "action too long",
			event: Event{
				ActorType: ActorSystem,
				Action:    strings.Repeat("a", 121),
				Outcome:   OutcomeSuccess,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := &fakeDB{}
			err := NewWriter(db).Write(context.Background(), test.event)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if db.calls != 0 {
				t.Fatalf("expected no database call, got %d", db.calls)
			}
		})
	}
}

func TestWriterReturnsDatabaseError(t *testing.T) {
	db := &fakeDB{err: errors.New("database unavailable")}
	err := NewWriter(db).Write(context.Background(), Event{
		ActorType: ActorSystem,
		Action:    "system.run",
		Outcome:   OutcomeFailure,
	})
	if err == nil {
		t.Fatal("expected database error")
	}
	if !strings.Contains(err.Error(), "insert audit event") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWriterRequiresDatabase(t *testing.T) {
	var writer *Writer
	err := writer.Write(context.Background(), Event{})
	if err == nil {
		t.Fatal("expected missing database error")
	}

	err = NewWriter(nil).Write(context.Background(), Event{})
	if err == nil {
		t.Fatal("expected missing database error")
	}
}
