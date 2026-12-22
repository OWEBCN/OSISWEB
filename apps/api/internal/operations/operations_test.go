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

func TestValidMilestoneDateRange(t *testing.T) {
	start, _ := time.Parse(time.DateOnly, "2026-12-22")
	later, _ := time.Parse(time.DateOnly, "2026-12-23")
	earlier, _ := time.Parse(time.DateOnly, "2026-12-21")
	if !validMilestoneDateRange(nil, nil) || !validMilestoneDateRange(&start, nil) || !validMilestoneDateRange(nil, &start) || !validMilestoneDateRange(&start, &later) || !validMilestoneDateRange(&start, &start) {
		t.Fatal("valid milestone date range was rejected")
	}
	if validMilestoneDateRange(&start, &earlier) {
		t.Fatal("start date after due date was accepted")
	}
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

func TestValidMilestoneReorderItems(t *testing.T) {
	valid := []milestoneReorderItem{
		{ID: "11111111-1111-4111-8111-111111111111", ExpectedUpdatedAt: "2026-12-22T10:00:00Z"},
		{ID: "22222222-2222-4222-8222-222222222222", ExpectedUpdatedAt: "2026-12-22T10:01:00Z"},
	}
	if !validMilestoneReorderItems(valid) {
		t.Fatal("valid full reorder request was rejected")
	}
	tests := []struct {
		name  string
		items []milestoneReorderItem
	}{
		{name: "empty", items: nil},
		{name: "invalid id", items: []milestoneReorderItem{{ID: "bad", ExpectedUpdatedAt: "2026-12-22T10:00:00Z"}}},
		{name: "missing timestamp", items: []milestoneReorderItem{{ID: "11111111-1111-4111-8111-111111111111"}}},
		{name: "invalid timestamp", items: []milestoneReorderItem{{ID: "11111111-1111-4111-8111-111111111111", ExpectedUpdatedAt: "yesterday"}}},
		{name: "duplicate id", items: []milestoneReorderItem{valid[0], valid[0]}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if validMilestoneReorderItems(test.items) {
				t.Fatal("invalid reorder request was accepted")
			}
		})
	}
}


func TestValidChecklistTransition(t *testing.T) {
	allowed := [][2]string{
		{"not_started", "in_progress"},
		{"not_started", "submitted"},
		{"in_progress", "submitted"},
		{"submitted", "accepted"},
		{"submitted", "needs_revision"},
		{"needs_revision", "in_progress"},
		{"needs_revision", "submitted"},
	}
	for _, pair := range allowed {
		if !validChecklistTransition(pair[0], pair[1]) {
			t.Errorf("transition %q -> %q was rejected", pair[0], pair[1])
		}
	}
	rejected := [][2]string{
		{"not_started", "accepted"},
		{"in_progress", "accepted"},
		{"submitted", "in_progress"},
		{"accepted", "needs_revision"},
		{"accepted", "submitted"},
		{"needs_revision", "accepted"},
		{"unknown", "submitted"},
	}
	for _, pair := range rejected {
		if validChecklistTransition(pair[0], pair[1]) {
			t.Errorf("transition %q -> %q was accepted", pair[0], pair[1])
		}
	}
}

func TestValidChecklistStatus(t *testing.T) {
	for _, status := range []string{"not_started", "in_progress", "submitted", "accepted", "needs_revision"} {
		if !validChecklistStatus(status) {
			t.Errorf("status %q was rejected", status)
		}
	}
	for _, status := range []string{"", "draft", "approved", "closed", "unknown"} {
		if validChecklistStatus(status) {
			t.Errorf("status %q was accepted", status)
		}
	}
}
