package cleanup

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
)

var testDBSeq atomic.Int64

func setupDB(t *testing.T, models ...any) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:cleanup_test_%d?mode=memory&cache=shared", testDBSeq.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return db
}

func TestCleanupExpiredURLs(t *testing.T) {
	db := setupDB(t, &Models.Url{})

	now := time.Now().UTC()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	urls := []Models.Url{
		{ShortCode: "active1", OriginalUrl: "https://example.com/a", ExpiresAt: &future},
		{ShortCode: "expired1", OriginalUrl: "https://example.com/b", ExpiresAt: &past},
		{ShortCode: "never01", OriginalUrl: "https://example.com/c"},
		{ShortCode: "expired2", OriginalUrl: "https://example.com/d", ExpiresAt: &past, Banned: true},
	}
	for i := range urls {
		if err := db.Create(&urls[i]).Error; err != nil {
			t.Fatalf("failed to seed url: %v", err)
		}
	}

	deleted, err := CleanupExpiredURLs(db, now)
	if err != nil {
		t.Fatalf("CleanupExpiredURLs returned error: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}

	var remaining []Models.Url
	if err := db.Order("short_code").Find(&remaining).Error; err != nil {
		t.Fatalf("failed to query remaining urls: %v", err)
	}
	if len(remaining) != 2 {
		t.Fatalf("remaining rows = %d, want 2", len(remaining))
	}
	if remaining[0].ShortCode != "active1" || remaining[1].ShortCode != "never01" {
		t.Fatalf("unexpected remaining codes: %q, %q", remaining[0].ShortCode, remaining[1].ShortCode)
	}
}

func TestCleanupExpiredSessions(t *testing.T) {
	db := setupDB(t, &Models.Session{})

	now := time.Now().UTC()
	sessions := []Models.Session{
		{TokenHash: "expired-hash", UserID: 1, ExpiresAt: now.Add(-time.Minute)},
		{TokenHash: "active-hash", UserID: 1, ExpiresAt: now.Add(time.Hour)},
	}
	for i := range sessions {
		if err := db.Create(&sessions[i]).Error; err != nil {
			t.Fatalf("failed to seed session: %v", err)
		}
	}

	deleted, err := CleanupExpiredSessions(db, now)
	if err != nil {
		t.Fatalf("CleanupExpiredSessions returned error: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}

	var count int64
	if err := db.Model(&Models.Session{}).Count(&count).Error; err != nil {
		t.Fatalf("failed to count sessions: %v", err)
	}
	if count != 1 {
		t.Fatalf("remaining sessions = %d, want 1", count)
	}
}

func TestCleanupExpiredKeycloakAuthData(t *testing.T) {
	db := setupDB(t, &Models.OIDCState{}, &Models.PendingKeycloakLink{})

	now := time.Now().UTC()
	states := []Models.OIDCState{
		{StateHash: "expired-state", ExpiresAt: now.Add(-time.Minute)},
		{StateHash: "active-state", ExpiresAt: now.Add(time.Minute)},
	}
	for i := range states {
		if err := db.Create(&states[i]).Error; err != nil {
			t.Fatalf("failed to seed oidc state: %v", err)
		}
	}
	pending := []Models.PendingKeycloakLink{
		{TokenHash: "expired-pending", KeycloakSubject: "sub-1", Username: "kcuser", ExpiresAt: now.Add(-time.Minute)},
		{TokenHash: "active-pending", KeycloakSubject: "sub-2", Username: "other", ExpiresAt: now.Add(time.Minute)},
	}
	for i := range pending {
		if err := db.Create(&pending[i]).Error; err != nil {
			t.Fatalf("failed to seed pending keycloak link: %v", err)
		}
	}

	deletedStates, err := CleanupExpiredOIDCStates(db, now)
	if err != nil {
		t.Fatalf("CleanupExpiredOIDCStates returned error: %v", err)
	}
	if deletedStates != 1 {
		t.Fatalf("deleted states = %d, want 1", deletedStates)
	}

	deletedPending, err := CleanupExpiredPendingKeycloakLinks(db, now)
	if err != nil {
		t.Fatalf("CleanupExpiredPendingKeycloakLinks returned error: %v", err)
	}
	if deletedPending != 1 {
		t.Fatalf("deleted pending links = %d, want 1", deletedPending)
	}
}

func TestCleanupExpiredEmailAndPasswordTokens(t *testing.T) {
	db := setupDB(t, &Models.EmailVerificationToken{}, &Models.PasswordResetToken{})

	now := time.Now().UTC()
	emailTokens := []Models.EmailVerificationToken{
		{TokenHash: "expired-email", UserID: 1, Email: "a@example.com", ExpiresAt: now.Add(-time.Minute)},
		{TokenHash: "active-email", UserID: 2, Email: "b@example.com", ExpiresAt: now.Add(time.Minute)},
	}
	for i := range emailTokens {
		if err := db.Create(&emailTokens[i]).Error; err != nil {
			t.Fatalf("failed to seed email token: %v", err)
		}
	}
	resetTokens := []Models.PasswordResetToken{
		{TokenHash: "expired-reset", UserID: 1, ExpiresAt: now.Add(-time.Minute)},
		{TokenHash: "active-reset", UserID: 2, ExpiresAt: now.Add(time.Minute)},
	}
	for i := range resetTokens {
		if err := db.Create(&resetTokens[i]).Error; err != nil {
			t.Fatalf("failed to seed reset token: %v", err)
		}
	}

	deletedEmail, err := CleanupExpiredEmailVerificationTokens(db, now)
	if err != nil {
		t.Fatalf("CleanupExpiredEmailVerificationTokens returned error: %v", err)
	}
	if deletedEmail != 1 {
		t.Fatalf("deleted email tokens = %d, want 1", deletedEmail)
	}
	deletedReset, err := CleanupExpiredPasswordResetTokens(db, now)
	if err != nil {
		t.Fatalf("CleanupExpiredPasswordResetTokens returned error: %v", err)
	}
	if deletedReset != 1 {
		t.Fatalf("deleted reset tokens = %d, want 1", deletedReset)
	}
}
