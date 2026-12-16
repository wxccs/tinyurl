package auth

import (
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	if got := NormalizeEmail("  Alice@Example.COM "); got != "alice@example.com" {
		t.Fatalf("NormalizeEmail = %q", got)
	}
}

func TestValidateEmail(t *testing.T) {
	cases := []struct {
		name  string
		email string
		ok    bool
	}{
		{"valid", "alice@example.com", true},
		{"valid plus", "alice+tag@sub.example.com", true},
		{"empty", "", false},
		{"no at", "alice.example.com", false},
		{"no domain dot", "alice@example", false},
		{"two at", "alice@@example.com", false},
		{"display name", "Alice <alice@example.com>", false},
		{"leading space", " alice@example.com", false},
		{"trailing dot", "alice@example.com.", false},
		{"double dot domain", "alice@example..com", false},
		{"too long", strings.Repeat("a", 250) + "@example.com", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateEmail(tc.email)
			if tc.ok && err != nil {
				t.Fatalf("ValidateEmail(%q) unexpected error: %v", tc.email, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("ValidateEmail(%q) expected error", tc.email)
			}
		})
	}
}
