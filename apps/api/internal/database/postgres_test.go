package database

import (
	"context"
	"testing"
)

func TestOpenRequiresDatabaseURL(t *testing.T) {
	_, err := Open(context.Background(), "  ")
	if err == nil {
		t.Fatal("expected an error when DATABASE_URL is empty")
	}
	if err.Error() != "DATABASE_URL is required" {
		t.Fatalf("unexpected error: %v", err)
	}
}
