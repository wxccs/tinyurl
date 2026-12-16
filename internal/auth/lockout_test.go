package auth

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
)

var lockoutTestDBSeq atomic.Int64

func setupLockoutDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:lockout_test_%d?mode=memory&cache=shared", lockoutTestDBSeq.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&Models.User{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return db
}

func TestRecordFailedLoginAndLockout(t *testing.T) {
	db := setupLockoutDB(t)
	user := Models.User{Username: "alice", PasswordHash: "hash"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("failed to seed user: %v", err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	locked, err := RecordFailedLogin(db, user.ID, 3, 15*time.Minute, now)
	if err != nil || locked {
		t.Fatalf("first failure: locked=%v err=%v", locked, err)
	}
	locked, err = RecordFailedLogin(db, user.ID, 3, 15*time.Minute, now)
	if err != nil || locked {
		t.Fatalf("second failure: locked=%v err=%v", locked, err)
	}
	locked, err = RecordFailedLogin(db, user.ID, 3, 15*time.Minute, now)
	if err != nil || !locked {
		t.Fatalf("third failure: locked=%v err=%v, want locked", locked, err)
	}

	var reloaded Models.User
	if err := db.First(&reloaded, user.ID).Error; err != nil {
		t.Fatalf("failed to reload user: %v", err)
	}
	if reloaded.FailedLoginAttempts != 0 {
		t.Fatalf("failed attempts after lock = %d, want 0", reloaded.FailedLoginAttempts)
	}
	if reloaded.LockedUntil == nil || !reloaded.LockedUntil.Equal(now.Add(15*time.Minute)) {
		t.Fatalf("locked_until = %v, want %v", reloaded.LockedUntil, now.Add(15*time.Minute))
	}
	if !IsLocked(&reloaded, now.Add(time.Minute)) {
		t.Fatal("IsLocked should be true during lock")
	}
	if IsLocked(&reloaded, now.Add(15*time.Minute)) {
		t.Fatal("IsLocked should be false at expiry")
	}

	if err := ClearLoginFailures(db, user.ID); err != nil {
		t.Fatalf("ClearLoginFailures error: %v", err)
	}
	var afterClear Models.User
	if err := db.Where("id = ?", user.ID).First(&afterClear).Error; err != nil {
		t.Fatalf("failed to reload user: %v", err)
	}
	if afterClear.FailedLoginAttempts != 0 || afterClear.LockedUntil != nil {
		t.Fatalf("lockout state not cleared: attempts=%d locked=%v", afterClear.FailedLoginAttempts, afterClear.LockedUntil)
	}
}

func TestRecordFailedLoginDisabled(t *testing.T) {
	db := setupLockoutDB(t)
	user := Models.User{Username: "alice", PasswordHash: "hash"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("failed to seed user: %v", err)
	}
	locked, err := RecordFailedLogin(db, user.ID, 0, time.Minute, time.Now().UTC())
	if err != nil || locked {
		t.Fatalf("disabled lockout: locked=%v err=%v", locked, err)
	}
}
