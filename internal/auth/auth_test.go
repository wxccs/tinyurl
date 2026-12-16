package auth

import (
	"strings"
	"testing"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}
	if hash == "password123" {
		t.Fatal("password hash must not equal plaintext password")
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("expected bcrypt hash, got %q", hash)
	}
	if !CheckPassword(hash, "password123") {
		t.Fatal("CheckPassword should accept the correct password")
	}
	if CheckPassword(hash, "wrongpass") {
		t.Fatal("CheckPassword should reject the wrong password")
	}
}

func TestNormalizeUsername(t *testing.T) {
	if got := NormalizeUsername("  Alice  "); got != "alice" {
		t.Fatalf("NormalizeUsername = %q, want %q", got, "alice")
	}
}

func TestValidateUsername(t *testing.T) {
	cases := []struct {
		name     string
		username string
		wantErr  bool
	}{
		{"valid", "alice_01", false},
		{"valid with dash", "alice-01", false},
		{"too short", "ab", true},
		{"too long", strings.Repeat("a", 33), true},
		{"invalid characters", "alice@example.com", true},
		{"spaces inside", "alice bob", true},
		{"empty", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateUsername(tc.username)
			if tc.wantErr && err == nil {
				t.Fatalf("ValidateUsername(%q) expected error", tc.username)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("ValidateUsername(%q) unexpected error: %v", tc.username, err)
			}
		})
	}
}

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{"valid", "password123", false},
		{"too short", "short", true},
		{"too long", strings.Repeat("a", 73), true},
		{"valid unicode", "密码密码密码密码", false},
		{"empty", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePassword(tc.password)
			if tc.wantErr && err == nil {
				t.Fatalf("ValidatePassword expected error for %q", tc.password)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("ValidatePassword unexpected error for %q: %v", tc.password, err)
			}
		})
	}
}

func TestNewSessionToken(t *testing.T) {
	token, hash, err := NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken returned error: %v", err)
	}
	if len(token) != 64 {
		t.Fatalf("token length = %d, want 64", len(token))
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64", len(hash))
	}
	if token == hash {
		t.Fatal("token hash must not equal raw token")
	}
	if got := HashToken(token); got != hash {
		t.Fatalf("HashToken(token) = %q, want %q", got, hash)
	}

	token2, hash2, err := NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken returned error: %v", err)
	}
	if token2 == token || hash2 == hash {
		t.Fatal("session tokens must be unique")
	}
}
