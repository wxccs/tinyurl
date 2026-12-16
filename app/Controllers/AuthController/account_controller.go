package AuthController

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Controllers"
	"github.com/wxccs/tinyurl/app/Middlewares"
	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/auth"
	"github.com/wxccs/tinyurl/internal/i18n"
	"github.com/wxccs/tinyurl/internal/mailer"
)

var errInvalidToken = errors.New("invalid or expired token")

type emailTokenRequest struct {
	Token string `json:"token" binding:"required"`
}

type forgotPasswordRequest struct {
	Email string `json:"email" binding:"required"`
}

type resetPasswordRequest struct {
	Token       string `json:"token" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}

type preferencesRequest struct {
	Language string `json:"language" binding:"required"`
}

func emailVerificationTTL() time.Duration {
	hours := 24
	if global.Config != nil && global.Config.Auth.EmailVerificationTTLHours > 0 {
		hours = global.Config.Auth.EmailVerificationTTLHours
	}
	return time.Duration(hours) * time.Hour
}

func passwordResetTTL() time.Duration {
	minutes := 60
	if global.Config != nil && global.Config.Auth.PasswordResetTTLMinutes > 0 {
		minutes = global.Config.Auth.PasswordResetTTLMinutes
	}
	return time.Duration(minutes) * time.Minute
}

func ensureMailer(c *gin.Context, funcName string) bool {
	if global.Mailer != nil {
		return true
	}
	global.Log.WithField("func", funcName).Warn("email service is not configured")
	Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "email service is not configured", nil).
		ResponseJson(http.StatusServiceUnavailable, c)
	return false
}

func externalBaseURL(c *gin.Context) string {
	if global.Config != nil {
		if base := strings.TrimSpace(global.Config.Server.PublicURL); base != "" {
			return strings.TrimRight(base, "/")
		}
	}
	scheme := "http"
	if isSecureRequest(c) {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

func newEmailVerificationToken(userID uint64, email string, ttl time.Duration) (string, error) {
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	err = global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&Models.EmailVerificationToken{}).Error; err != nil {
			return err
		}
		return tx.Create(&Models.EmailVerificationToken{
			TokenHash: tokenHash,
			UserID:    userID,
			Email:     email,
			ExpiresAt: time.Now().UTC().Add(ttl),
		}).Error
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func newPasswordResetToken(userID uint64, ttl time.Duration) (string, error) {
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	err = global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&Models.PasswordResetToken{}).Error; err != nil {
			return err
		}
		return tx.Create(&Models.PasswordResetToken{
			TokenHash: tokenHash,
			UserID:    userID,
			ExpiresAt: time.Now().UTC().Add(ttl),
		}).Error
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func sendVerificationEmail(c *gin.Context, user *Models.User, email, token string) error {
	if global.Mailer == nil {
		return mailer.ErrNotConfigured
	}
	link := externalBaseURL(c) + "/?verify_email=" + url.QueryEscape(token)
	hours := int(emailVerificationTTL() / time.Hour)
	subject, body := i18n.VerificationEmail(user.Language, user.Username, link, hours)
	return global.Mailer.Send(c.Request.Context(), mailer.Message{
		To:      email,
		Subject: subject,
		Body:    body,
	})
}

func sendPasswordResetEmail(c *gin.Context, user *Models.User, email, token string) error {
	if global.Mailer == nil {
		return mailer.ErrNotConfigured
	}
	link := externalBaseURL(c) + "/?reset_password=" + url.QueryEscape(token)
	minutes := int(passwordResetTTL() / time.Minute)
	subject, body := i18n.PasswordResetEmail(user.Language, user.Username, link, minutes)
	return global.Mailer.Send(c.Request.Context(), mailer.Message{
		To:      email,
		Subject: subject,
		Body:    body,
	})
}

func VerifyEmail(c *gin.Context) {
	funcName := "app.Controllers.AuthController.VerifyEmail"

	var req emailTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid email verification request")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "token is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	rawToken := strings.TrimSpace(req.Token)
	if rawToken == "" {
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "token is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	now := time.Now().UTC()
	var token Models.EmailVerificationToken
	result := global.DB.Where("token_hash = ?", auth.HashToken(rawToken)).First(&token)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).Warn("invalid email verification token")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid or expired verification token", nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		global.Log.WithField("func", funcName).WithError(result.Error).Error("failed to query email verification token")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to verify email", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	if !token.ExpiresAt.After(now) {
		if err := global.DB.Delete(&token).Error; err != nil {
			global.Log.WithField("func", funcName).WithError(err).Warn("failed to delete expired email verification token")
		}
		global.Log.WithField("func", funcName).Warn("expired email verification token")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid or expired verification token", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	var user Models.User
	if err := global.DB.First(&user, token.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("user_id", token.UserID).Warn("user not found for email verification token")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid or expired verification token", nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		global.Log.WithField("func", funcName).WithError(err).Error("failed to query user for email verification")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to verify email", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	if user.Banned {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("banned user attempted email verification")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "account is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}
	if auth.NormalizeEmail(token.Email) != auth.NormalizeEmail(user.Email) {
		if err := global.DB.Where("user_id = ?", user.ID).Delete(&Models.EmailVerificationToken{}).Error; err != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Warn("failed to delete stale email verification token")
		}
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("email verification token does not match user email")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid or expired verification token", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	err := global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Models.User{}).Where("id = ?", user.ID).Update("email_verified", true).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", user.ID).Delete(&Models.EmailVerificationToken{}).Error
	})
	if err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to mark email verified")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to verify email", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	user.EmailVerified = true
	user.SyncComputed()
	global.Log.WithField("func", funcName).WithField("user_id", user.ID).Info("email verified")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}

func ResendVerification(c *gin.Context) {
	funcName := "app.Controllers.AuthController.ResendVerification"

	var req struct {
		Email string `json:"email"`
	}
	_ = c.ShouldBindJSON(&req)
	user := Middlewares.GetCurrentUser(c)
	if user == nil {
		email := auth.NormalizeEmail(req.Email)
		if err := auth.ValidateEmail(email); err != nil {
			global.Log.WithField("func", funcName).Warn("invalid email in resend verification request")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		if !ensureMailer(c, funcName) {
			return
		}
		var candidate Models.User
		err := global.DB.Where("email = ? AND email_verified = ? AND banned = ?", email, false, false).First(&candidate).Error
		if err == nil {
			token, tokenErr := newEmailVerificationToken(candidate.ID, candidate.Email, emailVerificationTTL())
			if tokenErr != nil {
				global.Log.WithField("func", funcName).WithField("user_id", candidate.ID).WithError(tokenErr).Error("failed to create email verification token")
			} else if sendErr := sendVerificationEmail(c, &candidate, candidate.Email, token); sendErr != nil {
				global.Log.WithField("func", funcName).WithField("user_id", candidate.ID).WithError(sendErr).Error("failed to send verification email")
			} else {
				global.Log.WithField("func", funcName).WithField("user_id", candidate.ID).Info("verification email resent")
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithError(err).Error("failed to query user for resend verification")
		}
		Controllers.NewResponse(Controllers.RESPONSE_OK, "if an unverified account exists, a verification email has been sent", nil).ResponseJson(http.StatusOK, c)
		return
	}
	if strings.TrimSpace(user.Email) == "" {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("cannot resend verification without email")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "email is not set", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if user.EmailVerified {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("email already verified")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "email already verified", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if !ensureMailer(c, funcName) {
		return
	}

	token, err := newEmailVerificationToken(user.ID, user.Email, emailVerificationTTL())
	if err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to create email verification token")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to create verification token", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	if err := sendVerificationEmail(c, user, user.Email, token); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to send verification email")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to send verification email", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	global.Log.WithField("func", funcName).WithField("user_id", user.ID).Info("verification email resent")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", nil).ResponseJson(http.StatusOK, c)
}

func ForgotPassword(c *gin.Context) {
	funcName := "app.Controllers.AuthController.ForgotPassword"

	var req forgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid forgot password request")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "email is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	email := auth.NormalizeEmail(req.Email)
	if err := auth.ValidateEmail(email); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid email in forgot password request")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if !ensureMailer(c, funcName) {
		return
	}

	var user Models.User
	err := global.DB.Where("email = ? AND banned = ?", email, false).First(&user).Error
	if err == nil {
		token, tokenErr := newPasswordResetToken(user.ID, passwordResetTTL())
		if tokenErr != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(tokenErr).Error("failed to create password reset token")
		} else if sendErr := sendPasswordResetEmail(c, &user, email, token); sendErr != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(sendErr).Error("failed to send password reset email")
		} else {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).Info("password reset email sent")
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to query user for password reset")
	}

	Controllers.NewResponse(Controllers.RESPONSE_OK, "if the email is registered, a password reset email has been sent", nil).ResponseJson(http.StatusOK, c)
}

func ResetPassword(c *gin.Context) {
	funcName := "app.Controllers.AuthController.ResetPassword"

	var req resetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid reset password request")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "token and new password are required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	rawToken := strings.TrimSpace(req.Token)
	if rawToken == "" {
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "token and new password are required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if err := auth.ValidatePassword(req.NewPassword); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid new password in reset password request")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to hash new password")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to reset password", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	now := time.Now().UTC()
	tokenHash := auth.HashToken(rawToken)
	var userID uint64
	err = global.DB.Transaction(func(tx *gorm.DB) error {
		var token Models.PasswordResetToken
		if err := tx.Where("token_hash = ?", tokenHash).First(&token).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errInvalidToken
			}
			return err
		}
		if !token.ExpiresAt.After(now) {
			return errInvalidToken
		}
		result := tx.Where("id = ?", token.ID).Delete(&Models.PasswordResetToken{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errInvalidToken
		}
		var user Models.User
		if err := tx.First(&user, token.UserID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errInvalidToken
			}
			return err
		}
		userID = user.ID
		if err := tx.Model(&Models.User{}).Where("id = ?", user.ID).Updates(map[string]interface{}{
			"password_hash":         newHash,
			"failed_login_attempts": 0,
			"locked_until":          gorm.Expr("NULL"),
		}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&Models.Session{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", user.ID).Delete(&Models.PasswordResetToken{}).Error
	})
	if errors.Is(err, errInvalidToken) {
		global.Log.WithField("func", funcName).Warn("invalid or expired password reset token")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid or expired reset token", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to reset password")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to reset password", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	global.Log.WithField("func", funcName).WithField("user_id", userID).Info("password reset completed")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", nil).ResponseJson(http.StatusOK, c)
}

func ChangePassword(c *gin.Context) {
	funcName := "app.Controllers.AuthController.ChangePassword"
	user := Middlewares.GetCurrentUser(c)
	if user == nil {
		global.Log.WithField("func", funcName).Warn("login required")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("invalid change password request")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "current password and new password are required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if user.PasswordHash == "" {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("account has no local password")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "account has no local password", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if !auth.CheckPassword(user.PasswordHash, req.CurrentPassword) {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("invalid current password")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "invalid current password", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}
	if err := auth.ValidatePassword(req.NewPassword); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("invalid new password")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to hash new password")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to change password", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	err = global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Models.User{}).Where("id = ?", user.ID).Updates(map[string]interface{}{
			"password_hash":         newHash,
			"failed_login_attempts": 0,
			"locked_until":          gorm.Expr("NULL"),
		}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", user.ID).Delete(&Models.Session{}).Error
	})
	if err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to update password")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to change password", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	user.PasswordHash = newHash
	user.FailedLoginAttempts = 0
	user.LockedUntil = nil
	user.SyncComputed()
	if err := createSession(c, user); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to create session after password change")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to create session", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	global.Log.WithField("func", funcName).WithField("user_id", user.ID).Info("password changed")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}

func UpdatePreferences(c *gin.Context) {
	funcName := "app.Controllers.AuthController.UpdatePreferences"

	user := Middlewares.GetCurrentUser(c)
	if user == nil {
		global.Log.WithField("func", funcName).Warn("login required")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}
	var req preferencesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("invalid preferences request")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "language is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	language := i18n.NormalizeLanguage(req.Language)
	if language == "" {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("language", req.Language).Warn("unsupported language")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "unsupported language", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if err := global.DB.Model(&Models.User{}).Where("id = ?", user.ID).Update("language", language).Error; err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to update language preference")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to update preferences", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	user.Language = language
	user.SyncComputed()
	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("language", language).Info("language preference updated")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}
