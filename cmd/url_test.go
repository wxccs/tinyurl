package cmd

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
)

var urlOwnerTestDBSeq atomic.Int64

func setupURLOwnerDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:url_owner_test_%d?mode=memory&cache=shared", urlOwnerTestDBSeq.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&Models.Url{}, &Models.User{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return db
}

func TestUpdateURLOwner(t *testing.T) {
	db := setupURLOwnerDB(t)

	alice := Models.User{Username: "alice", PasswordHash: "hash"}
	bob := Models.User{Username: "bob", PasswordHash: "hash"}
	if err := db.Create(&alice).Error; err != nil {
		t.Fatalf("failed to seed alice: %v", err)
	}
	if err := db.Create(&bob).Error; err != nil {
		t.Fatalf("failed to seed bob: %v", err)
	}
	urlRow := Models.Url{ShortCode: "abc1234", OriginalUrl: "https://example.com/a"}
	if err := db.Create(&urlRow).Error; err != nil {
		t.Fatalf("failed to seed url: %v", err)
	}

	owner, err := updateURLOwner(db, "abc1234", "Alice")
	if err != nil {
		t.Fatalf("updateURLOwner returned error: %v", err)
	}
	if owner != "alice" {
		t.Fatalf("owner = %q, want alice", owner)
	}
	var reloaded Models.Url
	if err := db.Where("short_code = ?", "abc1234").First(&reloaded).Error; err != nil {
		t.Fatalf("failed to reload url: %v", err)
	}
	if reloaded.UserID == nil || *reloaded.UserID != alice.ID {
		t.Fatalf("url user_id = %v, want %d", reloaded.UserID, alice.ID)
	}

	owner, err = updateURLOwner(db, "abc1234", "bob")
	if err != nil {
		t.Fatalf("updateURLOwner to bob returned error: %v", err)
	}
	if owner != "bob" {
		t.Fatalf("owner = %q, want bob", owner)
	}
	if err := db.Where("short_code = ?", "abc1234").First(&reloaded).Error; err != nil {
		t.Fatalf("failed to reload url: %v", err)
	}
	if reloaded.UserID == nil || *reloaded.UserID != bob.ID {
		t.Fatalf("url user_id = %v, want %d", reloaded.UserID, bob.ID)
	}

	owner, err = updateURLOwner(db, "abc1234", "-")
	if err != nil {
		t.Fatalf("updateURLOwner clear returned error: %v", err)
	}
	if owner != "" {
		t.Fatalf("cleared owner = %q, want empty", owner)
	}
	if err := db.Where("short_code = ?", "abc1234").First(&reloaded).Error; err != nil {
		t.Fatalf("failed to reload url: %v", err)
	}
	if reloaded.UserID != nil {
		t.Fatalf("url user_id after clear = %v, want nil", reloaded.UserID)
	}

	if _, err := updateURLOwner(db, "missing", "alice"); !errors.Is(err, ErrShortURLNotFound) {
		t.Fatalf("missing url error = %v, want ErrShortURLNotFound", err)
	}
	if _, err := updateURLOwner(db, "abc1234", "nobody"); !errors.Is(err, ErrOwnerNotFound) {
		t.Fatalf("missing user error = %v, want ErrOwnerNotFound", err)
	}
}
