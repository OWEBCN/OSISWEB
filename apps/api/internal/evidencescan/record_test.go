package evidencescan

import (
	"context"
	"errors"
	"testing"
)

func TestRecordTerminalResultValidatesBeforeDatabaseUse(t *testing.T) {
	validID := "00000000-0000-4000-8000-000000000001"
	tests := []struct {
		name    string
		ctx     context.Context
		id      string
		verdict Verdict
		wantErr error
		wantMsg string
	}{
		{name: "nil context", ctx: nil, id: validID, verdict: VerdictClean, wantErr: ErrInvalidInput},
		{name: "invalid UUID", ctx: context.Background(), id: "not-a-uuid", verdict: VerdictClean, wantMsg: "evidence version ID must be a UUID"},
		{name: "pending is not terminal", ctx: context.Background(), id: validID, verdict: "pending", wantErr: ErrInvalidVerdict},
		{name: "unknown verdict", ctx: context.Background(), id: validID, verdict: "unknown", wantErr: ErrInvalidVerdict},
		{name: "missing transaction", ctx: context.Background(), id: validID, verdict: VerdictClean, wantMsg: "evidence scan database transaction is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := RecordTerminalResult(tt.ctx, nil, tt.id, tt.verdict)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
			if tt.wantMsg != "" && err.Error() != tt.wantMsg {
				t.Fatalf("expected %q, got %q", tt.wantMsg, err.Error())
			}
		})
	}
}

func TestValidEvidenceUUID(t *testing.T) {
	if !validEvidenceUUID("00000000-0000-4000-8000-000000000001") {
		t.Fatal("expected canonical UUID to be accepted")
	}
	for _, value := range []string{"", "not-a-uuid", "00000000000040008000000000000001", "00000000-0000-4000-8000-00000000000Z"} {
		if validEvidenceUUID(value) {
			t.Fatalf("expected %q to be rejected", value)
		}
	}
}
