package password

import (
	"errors"
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	encoded, err := Hash("correct horse battery staple")
	if err != nil {
		t.Fatalf("Hash returned error: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected encoded hash format: %q", encoded)
	}

	ok, err := Verify(encoded, "correct horse battery staple")
	if err != nil {
		t.Fatalf("Verify returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected password to verify")
	}

	ok, err = Verify(encoded, "incorrect password")
	if err != nil {
		t.Fatalf("Verify returned error for mismatch: %v", err)
	}
	if ok {
		t.Fatal("expected incorrect password not to verify")
	}
}

func TestHashUsesUniqueSalts(t *testing.T) {
	first, err := Hash("same password")
	if err != nil {
		t.Fatalf("first Hash returned error: %v", err)
	}
	second, err := Hash("same password")
	if err != nil {
		t.Fatalf("second Hash returned error: %v", err)
	}
	if first == second {
		t.Fatal("expected independently salted hashes to differ")
	}
}

func TestHashRejectsInvalidPasswordInput(t *testing.T) {
	_, err := Hash("")
	if !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("expected ErrEmptyPassword, got %v", err)
	}

	_, err = Hash(strings.Repeat("a", maxPasswordBytes+1))
	if !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("expected ErrPasswordTooLong, got %v", err)
	}
}

func TestVerifyRejectsInvalidPasswordInput(t *testing.T) {
	_, err := Verify("not-a-hash", "")
	if !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("expected ErrEmptyPassword, got %v", err)
	}
}

func TestVerifyRejectsMalformedOrUnsafeHashes(t *testing.T) {
	tests := []string{
		"",
		"not-a-hash",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$YWJjZGVmZ2hpamtsbW5vcA",
		"$argon2id$v=16$m=19456,t=2,p=1$c2FsdHNhbHQ$YWJjZGVmZ2hpamtsbW5vcA",
		"$argon2id$v=19$m=999999999,t=2,p=1$c2FsdHNhbHQ$YWJjZGVmZ2hpamtsbW5vcA",
		"$argon2id$v=19$m=19456,t=999,p=1$c2FsdHNhbHQ$YWJjZGVmZ2hpamtsbW5vcA",
		"$argon2id$v=19$m=19456,t=2,p=999$c2FsdHNhbHQ$YWJjZGVmZ2hpamtsbW5vcA",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$%%%invalid",
	}
	for _, encoded := range tests {
		t.Run(encoded, func(t *testing.T) {
			ok, err := Verify(encoded, "some password")
			if ok {
				t.Fatal("malformed hash must not verify")
			}
			if !errors.Is(err, ErrInvalidHash) {
				t.Fatalf("expected ErrInvalidHash, got %v", err)
			}
		})
	}
}

func TestVerifyRejectsOversizedPassword(t *testing.T) {
	_, err := Verify("$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$YWJjZGVmZ2hpamtsbW5vcA", strings.Repeat("a", maxPasswordBytes+1))
	if !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("expected ErrPasswordTooLong, got %v", err)
	}
}
