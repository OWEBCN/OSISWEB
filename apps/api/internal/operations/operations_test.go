package operations

import (
	"testing"
	"time"
)

func TestParseOptionalDate(t *testing.T) {
	t.Run("nil is absent", func(t *testing.T) {
		value, err := parseOptionalDate(nil)
		if err != nil || value != nil {
			t.Fatalf("parseOptionalDate(nil) = (%v, %v), want (nil, nil)", value, err)
		}
	})
	t.Run("blank is absent", func(t *testing.T) {
		raw := "  "
		value, err := parseOptionalDate(&raw)
		if err != nil || value != nil {
			t.Fatalf("parseOptionalDate(blank) = (%v, %v), want (nil, nil)", value, err)
		}
	})
	t.Run("valid calendar date", func(t *testing.T) {
		raw := "2026-12-22"
		value, err := parseOptionalDate(&raw)
		if err != nil {
			t.Fatalf("parseOptionalDate(valid) error = %v", err)
		}
		if got := value.Format(time.DateOnly); got != raw {
			t.Fatalf("parsed date = %q, want %q", got, raw)
		}
	})
	t.Run("invalid calendar date", func(t *testing.T) {
		raw := "2026-02-30"
		if _, err := parseOptionalDate(&raw); err == nil {
			t.Fatal("parseOptionalDate(invalid) error = nil, want error")
		}
	})
}

func TestValidOperationsUUID(t *testing.T) {
	if !validOperationsUUID("11111111-1111-4111-8111-111111111111") {
		t.Fatal("valid UUID was rejected")
	}
	for _, value := range []string{"", "not-a-uuid", "11111111111141118111111111111111", "11111111-1111-4111-8111-11111111111z"} {
		if validOperationsUUID(value) {
			t.Errorf("validOperationsUUID(%q) = true, want false", value)
		}
	}
}

func TestValidMilestoneSortOrder(t *testing.T) {
	if !validMilestoneSortOrder(nil) {
		t.Fatal("nil sort order should preserve the current value")
	}
	for _, value := range []int{0, 1, 1000000} {
		if !validMilestoneSortOrder(&value) {
			t.Errorf("validMilestoneSortOrder(%d) = false, want true", value)
		}
	}
	for _, value := range []int{-1, 1000001} {
		if validMilestoneSortOrder(&value) {
			t.Errorf("validMilestoneSortOrder(%d) = true, want false", value)
		}
	}
}
