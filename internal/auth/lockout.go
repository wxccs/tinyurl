package auth

import (
	"time"

	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
)

func IsLocked(user *Models.User, now time.Time) bool {
	return user.LockedUntil != nil && user.LockedUntil.After(now)
}

func ClearLoginFailures(db *gorm.DB, userID uint64) error {
	return db.Model(&Models.User{}).
		Where("id = ?", userID).
		Updates(map[string]interface{}{
			"failed_login_attempts": 0,
			"locked_until":          gorm.Expr("NULL"),
		}).Error
}

// RecordFailedLogin increments the failure counter and locks the account when
// maxAttempts is reached. It returns true when the account became locked.
func RecordFailedLogin(db *gorm.DB, userID uint64, maxAttempts int, lockoutDuration time.Duration, now time.Time) (bool, error) {
	if maxAttempts <= 0 {
		return false, nil
	}
	locked := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var user Models.User
		if err := tx.First(&user, userID).Error; err != nil {
			return err
		}
		attempts := user.FailedLoginAttempts + 1
		updates := map[string]interface{}{}
		if attempts >= maxAttempts {
			updates["failed_login_attempts"] = 0
			updates["locked_until"] = now.Add(lockoutDuration)
			locked = true
		} else {
			updates["failed_login_attempts"] = attempts
		}
		return tx.Model(&Models.User{}).Where("id = ?", userID).Updates(updates).Error
	})
	return locked, err
}
