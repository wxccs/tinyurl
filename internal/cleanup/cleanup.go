package cleanup

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
)

func CleanupExpiredURLs(db *gorm.DB, now time.Time) (int64, error) {
	result := db.Where("expires_at IS NOT NULL AND expires_at <= ?", now).Delete(&Models.Url{})
	return result.RowsAffected, result.Error
}

func CleanupExpiredSessions(db *gorm.DB, now time.Time) (int64, error) {
	result := db.Where("expires_at <= ?", now).Delete(&Models.Session{})
	return result.RowsAffected, result.Error
}

func CleanupExpiredOIDCStates(db *gorm.DB, now time.Time) (int64, error) {
	result := db.Where("expires_at <= ?", now).Delete(&Models.OIDCState{})
	return result.RowsAffected, result.Error
}

func CleanupExpiredPendingKeycloakLinks(db *gorm.DB, now time.Time) (int64, error) {
	result := db.Where("expires_at <= ?", now).Delete(&Models.PendingKeycloakLink{})
	return result.RowsAffected, result.Error
}

func CleanupExpiredEmailVerificationTokens(db *gorm.DB, now time.Time) (int64, error) {
	result := db.Where("expires_at <= ?", now).Delete(&Models.EmailVerificationToken{})
	return result.RowsAffected, result.Error
}

func CleanupExpiredPasswordResetTokens(db *gorm.DB, now time.Time) (int64, error) {
	result := db.Where("expires_at <= ?", now).Delete(&Models.PasswordResetToken{})
	return result.RowsAffected, result.Error
}

func Start(ctx context.Context, db *gorm.DB, interval time.Duration) {
	funcName := "internal.cleanup.Start"

	if interval <= 0 {
		interval = time.Hour
	}

	runOnce := func() {
		now := time.Now().UTC()
		urls, urlErr := CleanupExpiredURLs(db, now)
		if urlErr != nil {
			global.Log.WithField("func", funcName).WithError(urlErr).Error("failed to cleanup expired short urls")
		} else if urls > 0 {
			global.Log.WithField("func", funcName).WithField("count", urls).Info("expired short urls cleaned up")
		}

		sessions, sessionErr := CleanupExpiredSessions(db, now)
		if sessionErr != nil {
			global.Log.WithField("func", funcName).WithError(sessionErr).Error("failed to cleanup expired sessions")
		} else if sessions > 0 {
			global.Log.WithField("func", funcName).WithField("count", sessions).Info("expired sessions cleaned up")
		}

		states, stateErr := CleanupExpiredOIDCStates(db, now)
		if stateErr != nil {
			global.Log.WithField("func", funcName).WithError(stateErr).Error("failed to cleanup expired oidc states")
		} else if states > 0 {
			global.Log.WithField("func", funcName).WithField("count", states).Info("expired oidc states cleaned up")
		}

		pendingLinks, pendingErr := CleanupExpiredPendingKeycloakLinks(db, now)
		if pendingErr != nil {
			global.Log.WithField("func", funcName).WithError(pendingErr).Error("failed to cleanup expired keycloak pending links")
		} else if pendingLinks > 0 {
			global.Log.WithField("func", funcName).WithField("count", pendingLinks).Info("expired keycloak pending links cleaned up")
		}

		emailTokens, emailErr := CleanupExpiredEmailVerificationTokens(db, now)
		if emailErr != nil {
			global.Log.WithField("func", funcName).WithError(emailErr).Error("failed to cleanup expired email verification tokens")
		} else if emailTokens > 0 {
			global.Log.WithField("func", funcName).WithField("count", emailTokens).Info("expired email verification tokens cleaned up")
		}

		resetTokens, resetErr := CleanupExpiredPasswordResetTokens(db, now)
		if resetErr != nil {
			global.Log.WithField("func", funcName).WithError(resetErr).Error("failed to cleanup expired password reset tokens")
		} else if resetTokens > 0 {
			global.Log.WithField("func", funcName).WithField("count", resetTokens).Info("expired password reset tokens cleaned up")
		}
	}

	global.Log.WithField("func", funcName).WithField("interval", interval.String()).Info("cleanup worker started")
	runOnce()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			global.Log.WithField("func", funcName).Info("cleanup worker stopped")
			return
		case <-ticker.C:
			runOnce()
		}
	}
}
