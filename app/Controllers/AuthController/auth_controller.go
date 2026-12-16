package AuthController

import (
	"errors"
	"net/http"
	"strconv"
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
)

type credentialsRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type registerRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	Email    string `json:"email"`
	Language string `json:"language"`
}

const defaultSessionTTLHours = 168

func Register(c *gin.Context) {
	funcName := "app.Controllers.AuthController.Register"

	if !global.Config.Auth.AllowRegistration {
		global.Log.WithField("func", funcName).Warn("registration is disabled")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "registration is disabled", nil).ResponseJson(http.StatusForbidden, c)
		return
	}

	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid registration request body")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "username and password are required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	username := auth.NormalizeUsername(req.Username)
	if err := auth.ValidateUsername(username); err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).Warn("invalid username")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).Warn("invalid password")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	email := auth.NormalizeEmail(req.Email)
	if global.Config.Auth.RequireEmailVerification && email == "" {
		global.Log.WithField("func", funcName).WithField("username", username).Warn("email is required for registration")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "email is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if email != "" {
		if err := auth.ValidateEmail(email); err != nil {
			global.Log.WithField("func", funcName).WithField("username", username).Warn("invalid email")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		var emailCount int64
		if err := global.DB.Model(&Models.User{}).Where("email = ? AND email <> ''", email).Count(&emailCount).Error; err != nil {
			global.Log.WithField("func", funcName).WithError(err).Error("failed to check email uniqueness")
			Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to create user", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}
		if emailCount > 0 {
			global.Log.WithField("func", funcName).WithField("username", username).Warn("email already exists")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "email already exists", nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		if global.Mailer == nil {
			global.Log.WithField("func", funcName).WithField("username", username).Warn("email service is not configured")
			Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "email service is not configured", nil).ResponseJson(http.StatusServiceUnavailable, c)
			return
		}
	}

	language := i18n.NormalizeLanguage(req.Language)
	if language == "" {
		language = i18n.ParseAcceptLanguage(c.GetHeader("Accept-Language"))
	}

	var existing Models.User
	err := global.DB.Where("username = ?", username).First(&existing).Error
	if err == nil {
		global.Log.WithField("func", funcName).WithField("username", username).Warn("username already exists")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "username already exists", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to query user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to create user", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	passwordHash, err := auth.HashPassword(req.Password)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to hash password")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to create user", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	user := Models.User{
		Username:     username,
		PasswordHash: passwordHash,
		Email:        email,
		Language:     language,
	}
	if err := global.DB.Create(&user).Error; err != nil {
		var duplicate Models.User
		if lookupErr := global.DB.Where("username = ?", username).First(&duplicate).Error; lookupErr == nil {
			global.Log.WithField("func", funcName).WithField("username", username).Warn("username already exists")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "username already exists", nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		global.Log.WithField("func", funcName).WithError(err).Error("failed to create user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to create user", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	user.SyncComputed()

	if email != "" {
		token, tokenErr := newEmailVerificationToken(user.ID, email, emailVerificationTTL())
		if tokenErr != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(tokenErr).Error("failed to create email verification token")
			Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to create verification token", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}
		if sendErr := sendVerificationEmail(c, &user, email, token); sendErr != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(sendErr).Error("failed to send verification email")
			Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to send verification email", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}
	}

	if global.Config.Auth.RequireEmailVerification && !user.EmailVerified {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", user.Username).Info("user registered pending email verification")
		Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
		return
	}

	if err := createSession(c, &user); err != nil {
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to create session", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", user.Username).Info("user registered")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}

func Login(c *gin.Context) {
	funcName := "app.Controllers.AuthController.Login"

	var req credentialsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid login request body")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "username and password are required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	username := auth.NormalizeUsername(req.Username)
	var user Models.User
	err := global.DB.Where("username = ?", username).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			auth.CheckPassword("", req.Password)
			global.Log.WithField("func", funcName).WithField("username", username).Warn("invalid credentials")
			Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "invalid username or password", nil).ResponseJson(http.StatusUnauthorized, c)
			return
		}
		global.Log.WithField("func", funcName).WithError(err).Error("failed to query user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "login failed", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	now := time.Now().UTC()
	if auth.IsLocked(&user, now) {
		retry := int(user.LockedUntil.Sub(now).Seconds())
		if retry < 1 {
			retry = 1
		}
		c.Header("Retry-After", strconv.Itoa(retry))
		global.Log.WithField("func", funcName).WithField("username", username).Warn("account temporarily locked")
		Controllers.NewResponse(Controllers.RESPONSE_TOO_MANY_REQUESTS, "too many failed login attempts, try again later", nil).ResponseJson(http.StatusTooManyRequests, c)
		return
	}
	if user.LockedUntil != nil {
		if err := auth.ClearLoginFailures(global.DB, user.ID); err != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Warn("failed to clear expired login lockout")
		}
		user.FailedLoginAttempts = 0
		user.LockedUntil = nil
	}

	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		lockoutDuration := 15 * time.Minute
		if global.Config.Auth.LockoutDurationMinutes > 0 {
			lockoutDuration = time.Duration(global.Config.Auth.LockoutDurationMinutes) * time.Minute
		}
		locked, lockErr := auth.RecordFailedLogin(global.DB, user.ID, global.Config.Auth.MaxLoginAttempts, lockoutDuration, now)
		if lockErr != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(lockErr).Error("failed to record failed login")
		}
		if locked {
			retry := int(lockoutDuration.Seconds())
			if retry < 1 {
				retry = 1
			}
			c.Header("Retry-After", strconv.Itoa(retry))
			global.Log.WithField("func", funcName).WithField("username", username).Warn("account locked after failed login attempts")
			Controllers.NewResponse(Controllers.RESPONSE_TOO_MANY_REQUESTS, "too many failed login attempts, try again later", nil).ResponseJson(http.StatusTooManyRequests, c)
			return
		}
		global.Log.WithField("func", funcName).WithField("username", username).Warn("invalid credentials")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "invalid username or password", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	if user.Banned {
		global.Log.WithField("func", funcName).WithField("username", username).Warn("banned user attempted login")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "account is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}
	if global.Config.Auth.RequireEmailVerification && user.Email != "" && !user.EmailVerified {
		global.Log.WithField("func", funcName).WithField("username", username).Warn("unverified email attempted login")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "email verification required", nil).ResponseJson(http.StatusForbidden, c)
		return
	}
	if user.FailedLoginAttempts > 0 || user.LockedUntil != nil {
		if err := auth.ClearLoginFailures(global.DB, user.ID); err != nil {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Warn("failed to clear login failures")
		}
	}

	if err := createSession(c, &user); err != nil {
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to create session", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", user.Username).Info("user logged in")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}

func Logout(c *gin.Context) {
	funcName := "app.Controllers.AuthController.Logout"

	token, err := c.Cookie(auth.CookieName)
	if err == nil && token != "" {
		tokenHash := auth.HashToken(token)
		if err := global.DB.Where("token_hash = ?", tokenHash).Delete(&Models.Session{}).Error; err != nil {
			global.Log.WithField("func", funcName).WithError(err).Warn("failed to delete session")
		}
	}

	clearSessionCookie(c)
	global.Log.WithField("func", funcName).Debug("user logged out")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", nil).ResponseJson(http.StatusOK, c)
}

func Me(c *gin.Context) {
	funcName := "app.Controllers.AuthController.Me"

	user := Middlewares.GetCurrentUser(c)
	if user == nil {
		global.Log.WithField("func", funcName).Warn("not logged in")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).Debug("returning current user")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}

func createSession(c *gin.Context, user *Models.User) error {
	funcName := "app.Controllers.AuthController.createSession"

	ttlHours := defaultSessionTTLHours
	if global.Config != nil && global.Config.Auth.SessionTTLHours > 0 {
		ttlHours = global.Config.Auth.SessionTTLHours
	}
	ttl := time.Duration(ttlHours) * time.Hour

	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to generate session token")
		return err
	}

	if oldToken, cookieErr := c.Cookie(auth.CookieName); cookieErr == nil && oldToken != "" {
		if err := global.DB.Where("token_hash = ?", auth.HashToken(oldToken)).Delete(&Models.Session{}).Error; err != nil {
			global.Log.WithField("func", funcName).WithError(err).Warn("failed to delete previous session")
		}
	}

	session := Models.Session{
		TokenHash: tokenHash,
		UserID:    user.ID,
		ExpiresAt: time.Now().UTC().Add(ttl),
	}
	if err := global.DB.Create(&session).Error; err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Error("failed to persist session")
		return err
	}

	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(auth.CookieName, token, int(ttl.Seconds()), "/", "", isSecureRequest(c), true)
	global.Log.WithField("func", funcName).WithField("user_id", user.ID).Debug("session created")
	return nil
}

func clearSessionCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(auth.CookieName, "", -1, "/", "", isSecureRequest(c), true)
}

func isSecureRequest(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	proto := c.GetHeader("X-Forwarded-Proto")
	if idx := strings.Index(proto, ","); idx >= 0 {
		proto = proto[:idx]
	}
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}
