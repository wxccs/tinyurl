package AuthController

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Controllers"
	"github.com/wxccs/tinyurl/app/Middlewares"
	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/auth"
	"github.com/wxccs/tinyurl/internal/config"
	"github.com/wxccs/tinyurl/internal/i18n"
	"github.com/wxccs/tinyurl/internal/oidc"
)

const (
	keycloakStateCookieName   = "tinyurl_kc_state"
	keycloakPendingCookieName = "tinyurl_kc_pending"
	keycloakPendingCookiePath = "/api/auth/keycloak"
	keycloakPendingTTL        = 10 * time.Minute
	oidcStateTTL              = 10 * time.Minute
)

var keycloakHTTPClient = oidc.NewClient(10 * time.Second)

type pendingBindData struct {
	Username string `json:"username"`
}

type keycloakBindRequest struct {
	Password string `json:"password" binding:"required"`
}

func KeycloakLogin(c *gin.Context) {
	redirectToKeycloak(c, "app.Controllers.AuthController.KeycloakLogin", nil)
}

func KeycloakLink(c *gin.Context) {
	funcName := "app.Controllers.AuthController.KeycloakLink"

	user := Middlewares.GetCurrentUser(c)
	if user == nil {
		global.Log.WithField("func", funcName).Warn("login required")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	redirectToKeycloak(c, funcName, &user.ID)
}

func redirectToKeycloak(c *gin.Context, funcName string, linkUserID *uint64) {
	cfg, ok := loadKeycloakConfig(c)
	if !ok {
		return
	}

	provider, err := keycloakHTTPClient.Discover(c.Request.Context(), cfg.Issuer)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to discover keycloak endpoints")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to contact keycloak", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	state, err := issueOIDCState(linkUserID)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to generate keycloak state")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to start keycloak login", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	setStateCookie(c, state)

	redirectURI := keycloakRedirectURI(c, cfg)
	location := provider.AuthorizationURL(cfg.ClientID, redirectURI, cfg.Scopes, state)
	if location == "" {
		global.Log.WithField("func", funcName).Error("failed to build keycloak authorization url")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to start keycloak login", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("link", linkUserID != nil).Info("redirecting to keycloak")
	c.Redirect(http.StatusFound, location)
}

func KeycloakCallback(c *gin.Context) {
	funcName := "app.Controllers.AuthController.KeycloakCallback"

	cfg, ok := loadKeycloakConfig(c)
	if !ok {
		return
	}

	stateQuery := c.Query("state")
	stateCookie, cookieErr := c.Cookie(keycloakStateCookieName)
	if stateQuery == "" || cookieErr != nil || stateCookie == "" ||
		subtle.ConstantTimeCompare([]byte(stateCookie), []byte(stateQuery)) != 1 {
		global.Log.WithField("func", funcName).Warn("missing or mismatched keycloak state cookie")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid state", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	clearStateCookie(c)
	state, err := consumeOIDCState(stateQuery)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Warn("keycloak state validation failed")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid state", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	if providerErr := c.Query("error"); providerErr != "" {
		global.Log.WithField("func", funcName).WithField("error", providerErr).Warn("keycloak returned an error")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "keycloak authentication failed", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	code := c.Query("code")
	if code == "" {
		global.Log.WithField("func", funcName).Warn("missing authorization code")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "authorization code is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	ctx := c.Request.Context()
	provider, err := keycloakHTTPClient.Discover(ctx, cfg.Issuer)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to discover keycloak endpoints")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to contact keycloak", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	redirectURI := keycloakRedirectURI(c, cfg)
	token, err := keycloakHTTPClient.ExchangeCode(ctx, provider, cfg.ClientID, cfg.ClientSecret, redirectURI, code)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to exchange keycloak authorization code")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to authenticate with keycloak", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	userInfo, err := keycloakHTTPClient.UserInfo(ctx, provider, token.AccessToken)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to fetch keycloak userinfo")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to fetch keycloak user info", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	if state.UserID != nil {
		completeKeycloakLink(c, *state.UserID, userInfo)
		return
	}
	completeKeycloakLogin(c, userInfo)
}

func completeKeycloakLink(c *gin.Context, stateUserID uint64, info *oidc.UserInfo) {
	funcName := "app.Controllers.AuthController.completeKeycloakLink"

	currentUser := Middlewares.GetCurrentUser(c)
	if currentUser == nil {
		global.Log.WithField("func", funcName).Warn("login required for keycloak link")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}
	if currentUser.ID != stateUserID {
		global.Log.WithField("func", funcName).WithField("user_id", currentUser.ID).Warn("keycloak link state does not belong to current user")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid state", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	var user Models.User
	if err := global.DB.First(&user, stateUserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("user_id", stateUserID).Warn("user not found")
			Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
			return
		}
		global.Log.WithField("func", funcName).WithField("user_id", stateUserID).WithError(err).Error("failed to query user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to link keycloak account", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	if user.Banned {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("banned user attempted keycloak link")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "account is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}

	if err := auth.LinkKeycloakAccount(global.DB, &user, info.Sub); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Warn("failed to link keycloak account")
		switch {
		case errors.Is(err, auth.ErrAlreadyLinked), errors.Is(err, auth.ErrLinkedToOtherAccount):
			Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, err.Error(), nil).ResponseJson(http.StatusConflict, c)
		default:
			Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to link keycloak account", nil).ResponseJson(http.StatusInternalServerError, c)
		}
		return
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).Info("local account linked to keycloak")
	c.Redirect(http.StatusFound, "/")
}

func completeKeycloakLogin(c *gin.Context, info *oidc.UserInfo) {
	funcName := "app.Controllers.AuthController.completeKeycloakLogin"

	var user Models.User
	err := global.DB.Where("keycloak_subject = ?", info.Sub).First(&user).Error
	if err == nil {
		if user.Banned {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("banned keycloak user attempted login")
			Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "account is banned", nil).ResponseJson(http.StatusForbidden, c)
			return
		}
		if err := createSession(c, &user); err != nil {
			Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to create session", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", user.Username).Info("keycloak user logged in")
		c.Redirect(http.StatusFound, "/")
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to query keycloak user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to query user", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	candidate, err := findConfirmableLocalUser(info)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to check local username conflict")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to query user", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	if candidate != nil {
		token, err := createPendingKeycloakLink(candidate.Username, info.Sub)
		if err != nil {
			global.Log.WithField("func", funcName).WithError(err).Error("failed to create pending keycloak link")
			Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to start keycloak account binding", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}
		setPendingCookie(c, token)
		global.Log.WithField("func", funcName).WithField("username", candidate.Username).Info("keycloak login requires local password confirmation to bind")
		c.Redirect(http.StatusFound, "/?keycloak_bind=1")
		return
	}

	user, err = createKeycloakUser(info)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to provision keycloak user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to provision user", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	if user.Banned {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("banned keycloak user attempted login")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "account is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}

	if err := createSession(c, &user); err != nil {
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to create session", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", user.Username).Info("keycloak user logged in")
	c.Redirect(http.StatusFound, "/")
}

func KeycloakPending(c *gin.Context) {
	funcName := "app.Controllers.AuthController.KeycloakPending"

	record, err := getPendingKeycloakLink(c)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Warn("pending keycloak link not found")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "no pending keycloak link", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("username", record.Username).Debug("returning pending keycloak link")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", pendingBindData{Username: record.Username}).ResponseJson(http.StatusOK, c)
}

func KeycloakBind(c *gin.Context) {
	funcName := "app.Controllers.AuthController.KeycloakBind"

	var req keycloakBindRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid keycloak bind request body")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "password is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	pending, err := getPendingKeycloakLink(c)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Warn("pending keycloak link not found")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "no pending keycloak link", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	var user Models.User
	err = global.DB.Where("username = ?", pending.Username).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			deletePendingKeycloakLink(pending)
			clearPendingCookie(c)
			global.Log.WithField("func", funcName).WithField("username", pending.Username).Warn("pending keycloak user not found")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "pending keycloak link is invalid", nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		global.Log.WithField("func", funcName).WithError(err).Error("failed to query user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to bind keycloak account", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	if user.Banned {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("banned user attempted keycloak bind")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "account is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}
	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("invalid local password for keycloak bind")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "invalid password", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	if err := auth.LinkKeycloakAccount(global.DB, &user, pending.KeycloakSubject); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Warn("failed to bind keycloak account")
		switch {
		case errors.Is(err, auth.ErrAlreadyLinked), errors.Is(err, auth.ErrLinkedToOtherAccount):
			Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, err.Error(), nil).ResponseJson(http.StatusConflict, c)
		default:
			Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to bind keycloak account", nil).ResponseJson(http.StatusInternalServerError, c)
		}
		return
	}

	deletePendingKeycloakLink(pending)
	clearPendingCookie(c)

	if err := createSession(c, &user); err != nil {
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to create session", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", user.Username).Info("keycloak account bound to local user")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}

func KeycloakUnlink(c *gin.Context) {
	funcName := "app.Controllers.AuthController.KeycloakUnlink"

	currentUser := Middlewares.GetCurrentUser(c)
	if currentUser == nil {
		global.Log.WithField("func", funcName).Warn("login required")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	var user Models.User
	if err := global.DB.First(&user, currentUser.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("user_id", currentUser.ID).Warn("user not found")
			Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
			return
		}
		global.Log.WithField("func", funcName).WithField("user_id", currentUser.ID).WithError(err).Error("failed to query user")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to unlink keycloak account", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}
	if user.Banned {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("banned user attempted keycloak unlink")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "account is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}

	if err := auth.UnlinkKeycloakAccount(global.DB, &user); err != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(err).Warn("failed to unlink keycloak account")
		if errors.Is(err, auth.ErrNoLocalPasswordToUnlink) {
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to unlink keycloak account", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).Info("keycloak account unlinked")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", user).ResponseJson(http.StatusOK, c)
}

func issueOIDCState(userID *uint64) (string, error) {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	state := Models.OIDCState{
		StateHash: hash,
		UserID:    userID,
		ExpiresAt: time.Now().UTC().Add(oidcStateTTL),
	}
	if err := global.DB.Create(&state).Error; err != nil {
		return "", err
	}
	return token, nil
}

func consumeOIDCState(token string) (*Models.OIDCState, error) {
	hash := auth.HashToken(token)
	var state Models.OIDCState
	if err := global.DB.Where("state_hash = ?", hash).First(&state).Error; err != nil {
		return nil, err
	}

	result := global.DB.Where("id = ?", state.ID).Delete(&Models.OIDCState{})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if !state.ExpiresAt.After(time.Now().UTC()) {
		return nil, gorm.ErrRecordNotFound
	}
	return &state, nil
}

func findConfirmableLocalUser(info *oidc.UserInfo) (*Models.User, error) {
	base := keycloakUsernameBase(info)
	if base == "" {
		return nil, nil
	}

	var user Models.User
	err := global.DB.Where("username = ?", base).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if user.PasswordHash == "" || user.KeycloakSubject != nil {
		return nil, nil
	}
	return &user, nil
}

func createPendingKeycloakLink(username, subject string) (string, error) {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	pending := Models.PendingKeycloakLink{
		TokenHash:       hash,
		KeycloakSubject: subject,
		Username:        username,
		ExpiresAt:       time.Now().UTC().Add(keycloakPendingTTL),
	}
	if err := global.DB.Create(&pending).Error; err != nil {
		return "", err
	}
	return token, nil
}

func getPendingKeycloakLink(c *gin.Context) (*Models.PendingKeycloakLink, error) {
	token, err := c.Cookie(keycloakPendingCookieName)
	if err != nil || token == "" {
		return nil, gorm.ErrRecordNotFound
	}
	hash := auth.HashToken(token)
	var pending Models.PendingKeycloakLink
	if err := global.DB.Where("token_hash = ?", hash).First(&pending).Error; err != nil {
		return nil, err
	}
	if !pending.ExpiresAt.After(time.Now().UTC()) {
		deletePendingKeycloakLink(&pending)
		clearPendingCookie(c)
		return nil, gorm.ErrRecordNotFound
	}
	return &pending, nil
}

func deletePendingKeycloakLink(pending *Models.PendingKeycloakLink) {
	if err := global.DB.Where("id = ?", pending.ID).Delete(&Models.PendingKeycloakLink{}).Error; err != nil {
		global.Log.WithField("func", "app.Controllers.AuthController.deletePendingKeycloakLink").WithError(err).Warn("failed to delete pending keycloak link")
	}
}

func setPendingCookie(c *gin.Context, token string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(keycloakPendingCookieName, token, int(keycloakPendingTTL.Seconds()), keycloakPendingCookiePath, "", isSecureRequest(c), true)
}

func clearPendingCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(keycloakPendingCookieName, "", -1, keycloakPendingCookiePath, "", isSecureRequest(c), true)
}

func setStateCookie(c *gin.Context, state string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(keycloakStateCookieName, state, int(oidcStateTTL.Seconds()), keycloakPendingCookiePath, "", isSecureRequest(c), true)
}

func clearStateCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(keycloakStateCookieName, "", -1, keycloakPendingCookiePath, "", isSecureRequest(c), true)
}

func loadKeycloakConfig(c *gin.Context) (config.KeycloakConfig, bool) {
	funcName := "app.Controllers.AuthController.loadKeycloakConfig"

	cfg := global.Config.Auth.Keycloak
	if !cfg.Enabled {
		global.Log.WithField("func", funcName).Warn("keycloak is not enabled")
		Controllers.NewResponse(Controllers.RESPONSE_NOT_FOUND, "keycloak is not enabled", nil).ResponseJson(http.StatusNotFound, c)
		return cfg, false
	}
	if strings.TrimSpace(cfg.Issuer) == "" || strings.TrimSpace(cfg.ClientID) == "" {
		global.Log.WithField("func", funcName).Error("keycloak is enabled but issuer or client_id is missing")
		Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "keycloak configuration is incomplete", nil).ResponseJson(http.StatusInternalServerError, c)
		return cfg, false
	}
	if strings.TrimSpace(cfg.Scopes) == "" {
		cfg.Scopes = "openid profile email"
	}
	return cfg, true
}

func keycloakRedirectURI(c *gin.Context, cfg config.KeycloakConfig) string {
	if strings.TrimSpace(cfg.RedirectURL) != "" {
		return strings.TrimSpace(cfg.RedirectURL)
	}
	scheme := "http"
	if isSecureRequest(c) {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host + "/api/auth/keycloak/callback"
}

func createKeycloakUser(info *oidc.UserInfo) (Models.User, error) {
	funcName := "app.Controllers.AuthController.createKeycloakUser"

	subject := info.Sub
	username, err := uniqueKeycloakUsername(info)
	if err != nil {
		return Models.User{}, err
	}

	language := i18n.ResolveLanguage(info.Locale)
	email := auth.NormalizeEmail(info.Email)
	if email != "" && auth.ValidateEmail(email) != nil {
		email = ""
	}
	if email != "" {
		var emailCount int64
		if err := global.DB.Model(&Models.User{}).Where("email = ? AND email <> ''", email).Count(&emailCount).Error; err != nil {
			return Models.User{}, err
		}
		if emailCount > 0 {
			email = ""
		}
	}

	user := Models.User{
		Username:        username,
		KeycloakSubject: &subject,
		Email:           email,
		EmailVerified:   email != "" && info.EmailVerified,
		Language:        language,
	}
	if err := global.DB.Create(&user).Error; err != nil {
		// Concurrent callbacks may have provisioned the same subject first.
		var existing Models.User
		if lookupErr := global.DB.Where("keycloak_subject = ?", subject).First(&existing).Error; lookupErr == nil {
			return existing, nil
		}
		return Models.User{}, err
	}

	user.SyncComputed()
	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", user.Username).Info("keycloak user provisioned")
	return user, nil
}

func uniqueKeycloakUsername(info *oidc.UserInfo) (string, error) {
	base := keycloakUsernameBase(info)
	sum := sha256.Sum256([]byte(info.Sub))
	if base == "" {
		base = "kc_" + hex.EncodeToString(sum[:4])
	}

	candidate := base
	if len(candidate) > 32 {
		candidate = candidate[:32]
	}
	for attempt := 0; attempt < 10; attempt++ {
		var count int64
		if err := global.DB.Model(&Models.User{}).Where("username = ?", candidate).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}

		suffix := "_" + hex.EncodeToString(sum[:3])
		if attempt > 0 {
			suffix = fmt.Sprintf("_%s%d", hex.EncodeToString(sum[:2]), attempt)
		}
		trimmed := base
		maxBase := 32 - len(suffix)
		if len(trimmed) > maxBase {
			trimmed = trimmed[:maxBase]
		}
		candidate = trimmed + suffix
	}

	return "", errors.New("failed to generate unique username for keycloak user")
}

func keycloakUsernameBase(info *oidc.UserInfo) string {
	if candidate := keycloakUsernameCandidate(info.PreferredUsername); candidate != "" {
		return candidate
	}
	return keycloakUsernameCandidate(info.Email)
}

func keycloakUsernameCandidate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	candidate := auth.NormalizeUsername(raw)
	if auth.ValidateUsername(candidate) == nil {
		return candidate
	}
	if idx := strings.Index(candidate, "@"); idx > 0 {
		candidate = candidate[:idx]
		if auth.ValidateUsername(candidate) == nil {
			return candidate
		}
	}
	return ""
}
