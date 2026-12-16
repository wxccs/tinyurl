package ratelimit

import (
	"testing"
	"time"
)

func TestAllowWithinWindowAndReset(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := newLimiter(time.Minute, func() time.Time { return now })

	for i := 0; i < 2; i++ {
		allowed, retry := limiter.Allow("login:1.2.3.4", 2)
		if !allowed || retry != 0 {
			t.Fatalf("request %d: allowed=%v retry=%v, want allowed", i+1, allowed, retry)
		}
	}

	allowed, retry := limiter.Allow("login:1.2.3.4", 2)
	if allowed {
		t.Fatal("third request should be rate limited")
	}
	if retry != time.Minute {
		t.Fatalf("retryAfter = %v, want 1m", retry)
	}

	now = now.Add(30 * time.Second)
	allowed, retry = limiter.Allow("login:1.2.3.4", 2)
	if allowed || retry != 30*time.Second {
		t.Fatalf("half-window: allowed=%v retry=%v, want blocked 30s", allowed, retry)
	}

	now = now.Add(30 * time.Second)
	allowed, retry = limiter.Allow("login:1.2.3.4", 2)
	if !allowed || retry != 0 {
		t.Fatalf("after window: allowed=%v retry=%v, want allowed", allowed, retry)
	}
}

func TestAllowKeysAreIndependent(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := newLimiter(time.Minute, func() time.Time { return now })

	if allowed, _ := limiter.Allow("login:1.1.1.1", 1); !allowed {
		t.Fatal("first key should be allowed")
	}
	if allowed, _ := limiter.Allow("login:1.1.1.1", 1); allowed {
		t.Fatal("first key should be limited on second request")
	}
	if allowed, _ := limiter.Allow("login:2.2.2.2", 1); !allowed {
		t.Fatal("second key should have its own bucket")
	}
	if allowed, _ := limiter.Allow("register:1.1.1.1", 1); !allowed {
		t.Fatal("scope prefix should separate buckets")
	}
}

func TestAllowNonPositiveLimitIsUnlimited(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := newLimiter(time.Minute, func() time.Time { return now })
	for i := 0; i < 100; i++ {
		if allowed, _ := limiter.Allow("key", 0); !allowed {
			t.Fatalf("limit 0 should be unlimited, blocked at request %d", i+1)
		}
	}
	if len(limiter.entries) != 0 {
		t.Fatalf("limit 0 should not create entries, got %d", len(limiter.entries))
	}
}

func TestSweepRemovesExpiredEntries(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := newLimiter(time.Minute, func() time.Time { return now })
	if allowed, _ := limiter.Allow("old", 5); !allowed {
		t.Fatal("expected first request allowed")
	}
	if len(limiter.entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(limiter.entries))
	}
	now = now.Add(2 * time.Minute)
	if allowed, _ := limiter.Allow("new", 5); !allowed {
		t.Fatal("expected new key allowed")
	}
	if _, ok := limiter.entries["old"]; ok {
		t.Fatal("expired entry should have been swept")
	}
	if len(limiter.entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(limiter.entries))
	}
}
