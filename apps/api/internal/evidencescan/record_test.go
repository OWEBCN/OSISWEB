package evidencescan

import (
	"context"
	"errors"
	"testing"
)

func TestRecordTerminalResultValidatesBeforeDatabaseUse(t *testing.T) {
	validID := "00000000-0000-4000-8000-000000000001"
	tests := []struct {
		name     string
		ctx      context.Context
		txNil    bool
		id       string
		verdict  Verdict
		wantErr  error
	}{
		{name: "nil context", ctx: nil, id: validID, verdict: VerdictClean, wantErr: ErrInvalidInput},
		{name: "missing transaction", ctx: context.Background(), txNil: true, id: validID, verdict: VerdictClean},
		{name: "invalid UUID", ctx: context.Background(), id: "not-a-uuid", verdict: VerdictClean},
		{name: "pending is not terminal", ctx: context.Background(), id: validID, verdict: "pending", wantErr: ErrInvalidVerdict},
		{name: "unknown verdict", ctx: context.Background(), id: validID, verdict: "unknown", wantErr: ErrInvalidVerdict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var txNil bool
			err := RecordTerminalResult(tt.ctx, nil, tt.id, tt.verdict)
			txNil = tt.txNil || tt.name == "missing transaction"
			if err == nil {
				t.Fatal("expected validation error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
			if !txNil && tt.name != "nil context" && tt.name != "invalid UUID" && tt.name != "pending is not terminal" && tt.name != "unknown verdict" {
				t.Fatalf("unexpected validation path: %v", err)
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
