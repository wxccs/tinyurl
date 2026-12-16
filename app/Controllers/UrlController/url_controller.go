package UrlController

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Controllers"
	"github.com/wxccs/tinyurl/app/Middlewares"
	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
)

var base62Regex = regexp.MustCompile(`^[0-9a-zA-Z]+$`)

const maxExpireSeconds = int64(100 * 365 * 24 * 3600)

type ShortenRequest struct {
	URL       string  `json:"url" binding:"required"`
	ExpiresIn *int64  `json:"expires_in"`
	ExpiresAt *string `json:"expires_at"`
}

type ShortenResponse struct {
	ShortCode   string     `json:"short_code"`
	ShortUrl    string     `json:"short_url"`
	OriginalUrl string     `json:"original_url"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

func Shorten(c *gin.Context) {
	funcName := "app.Controllers.UrlController.Shorten"

	var req ShortenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid request body")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "url is required", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	currentUser := Middlewares.GetCurrentUser(c)
	if global.Config.Auth.RequireLoginForShorten && currentUser == nil {
		global.Log.WithField("func", funcName).Warn("anonymous user attempted to shorten url while login is required")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	parsed, err := validateHTTPURL(req.URL)
	if err != nil {
		global.Log.WithField("func", funcName).WithField("url", req.URL).Warn("invalid url")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	now := time.Now().UTC()
	expiresAt, err := parseExpiresAt(req.ExpiresIn, req.ExpiresAt, now, global.Config.ShortURL.MaxExpireHours)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Warn("invalid expiration")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	originalUrl := req.URL

	if isOwnShortUrl(c, parsed) {
		code := parsed.Path[1:]
		var existingShort Models.Url
		if result := global.DB.Where("short_code = ?", code).First(&existingShort); result.Error == nil {
			if existingShort.IsExpired(now) {
				if err := global.DB.Delete(&existingShort).Error; err != nil {
					global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Warn("failed to delete expired short url")
				}
			} else if !existingShort.Banned {
				originalUrl = existingShort.OriginalUrl
				global.Log.WithField("func", funcName).WithField("original_url", originalUrl).Info("resolved own short url to original")
			}
		}
	}

	if expiresAt == nil {
		query := global.DB.Where("original_url = ? AND banned = ? AND expires_at IS NULL", originalUrl, false)
		if currentUser != nil {
			query = query.Where("user_id = ?", currentUser.ID)
		} else {
			query = query.Where("user_id IS NULL")
		}

		var existing Models.Url
		result := query.First(&existing)
		if result.Error == nil {
			global.Log.WithField("func", funcName).WithField("short_code", existing.ShortCode).Info("returned existing short url")
			Controllers.NewResponse(Controllers.RESPONSE_OK, "success", ShortenResponse{
				ShortCode:   existing.ShortCode,
				ShortUrl:    buildShortURL(c, existing.ShortCode),
				OriginalUrl: existing.OriginalUrl,
				ExpiresAt:   existing.ExpiresAt,
			}).ResponseJson(http.StatusOK, c)
			return
		}
		if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithError(result.Error).Error("failed to query existing short url")
			Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to create short url", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}
	}

	var urlModel Models.Url
	const maxRetries = 5

	for i := 0; i < maxRetries; i++ {
		code, genErr := global.Generator.Generate()
		if genErr != nil {
			global.Log.WithField("func", funcName).WithError(genErr).Error("failed to generate short code")
			Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to generate short code", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}

		urlModel = Models.Url{
			ShortCode:   code,
			OriginalUrl: originalUrl,
			ExpiresAt:   expiresAt,
		}
		if currentUser != nil {
			userID := currentUser.ID
			urlModel.UserID = &userID
		}

		result := global.DB.Create(&urlModel)
		if result.Error == nil {
			global.Log.WithField("func", funcName).WithField("short_code", code).WithField("user_id", userIDValue(urlModel.UserID)).Info("short url created")
			Controllers.NewResponse(Controllers.RESPONSE_OK, "success", ShortenResponse{
				ShortCode:   code,
				ShortUrl:    buildShortURL(c, code),
				OriginalUrl: originalUrl,
				ExpiresAt:   expiresAt,
			}).ResponseJson(http.StatusOK, c)
			return
		}

		global.Log.WithField("func", funcName).WithField("short_code", code).WithField("attempt", i+1).WithError(result.Error).Warn("collision detected, retrying")
	}

	global.Log.WithField("func", funcName).Error("failed to generate unique short code after retries")
	Controllers.NewResponse(Controllers.RESPONSE_BACKEND_ERROR, "failed to generate unique short code", nil).ResponseJson(http.StatusInternalServerError, c)
}

func Redirect(c *gin.Context) {
	funcName := "app.Controllers.UrlController.Redirect"

	code := c.Param("code")
	if !base62Regex.MatchString(code) || len(code) != global.Config.ShortURL.Length {
		global.Log.WithField("func", funcName).WithField("code", code).Warn("invalid short code format")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid short url", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	var urlModel Models.Url
	result := global.DB.Where("short_code = ?", code).First(&urlModel)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("code", code).Warn("short code not found")
			Controllers.NewResponse(Controllers.RESPONSE_NOT_FOUND, "short url not found", nil).ResponseJson(http.StatusNotFound, c)
			return
		}
		global.Log.WithField("func", funcName).WithField("code", code).WithError(result.Error).Error("failed to query short url")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to query short url", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	now := time.Now().UTC()
	if urlModel.IsExpired(now) {
		if err := global.DB.Delete(&urlModel).Error; err != nil {
			global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Error("failed to delete expired short url")
		} else {
			global.Log.WithField("func", funcName).WithField("code", code).Info("expired short url deleted on access")
		}
		Controllers.NewResponse(Controllers.RESPONSE_NOT_FOUND, "short url expired", nil).ResponseJson(http.StatusGone, c)
		return
	}

	if urlModel.Banned {
		global.Log.WithField("func", funcName).WithField("code", code).Warn("banned short url access blocked")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "short url is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}

	if urlModel.UserID != nil {
		var owner Models.User
		ownerResult := global.DB.First(&owner, *urlModel.UserID)
		if ownerResult.Error != nil && !errors.Is(ownerResult.Error, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("code", code).WithError(ownerResult.Error).Error("failed to query short url owner")
			Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to query short url", nil).ResponseJson(http.StatusInternalServerError, c)
			return
		}
		if ownerResult.Error == nil && owner.Banned {
			global.Log.WithField("func", funcName).WithField("code", code).WithField("user_id", owner.ID).Warn("short url of banned user access blocked")
			Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "short url is unavailable", nil).ResponseJson(http.StatusForbidden, c)
			return
		}
	}

	global.Log.WithField("func", funcName).WithField("code", code).WithField("url", urlModel.OriginalUrl).Info("redirecting")
	c.Redirect(http.StatusFound, urlModel.OriginalUrl)
}

func isOwnShortUrl(c *gin.Context, parsed *url.URL) bool {
	if parsed.Host != c.Request.Host {
		return false
	}
	path := parsed.Path
	if len(path) < 2 {
		return false
	}
	code := path[1:]
	return base62Regex.MatchString(code) && len(code) == global.Config.ShortURL.Length
}

func validateHTTPURL(raw string) (*url.URL, error) {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("invalid url, must be http or https")
	}
	return parsed, nil
}

func parseExpiresAt(expiresIn *int64, expiresAt *string, now time.Time, maxHours int) (*time.Time, error) {
	if expiresIn != nil && expiresAt != nil {
		return nil, errors.New("expires_in and expires_at cannot both be specified")
	}
	if expiresIn != nil {
		return expiryFromSeconds(*expiresIn, now, maxHours)
	}
	if expiresAt != nil {
		return expiryFromString(*expiresAt, now, maxHours)
	}
	return nil, nil
}

func resolveUpdateExpires(req UpdateRequest, now time.Time, maxHours int) (*time.Time, bool, error) {
	if req.ExpiresIn != nil && req.ExpiresAt != nil {
		return nil, false, errors.New("expires_in and expires_at cannot both be specified")
	}
	if req.ExpiresIn == nil && req.ExpiresAt == nil {
		return nil, false, nil
	}
	if req.ExpiresIn != nil {
		expiry, err := expiryFromSeconds(*req.ExpiresIn, now, maxHours)
		return expiry, true, err
	}
	expiry, err := expiryFromString(*req.ExpiresAt, now, maxHours)
	return expiry, true, err
}

func expiryFromSeconds(seconds int64, now time.Time, maxHours int) (*time.Time, error) {
	if seconds < 0 {
		return nil, errors.New("expires_in must not be negative")
	}
	if seconds == 0 {
		return nil, nil
	}
	if seconds > maxExpireSeconds {
		return nil, errors.New("expires_in is too large")
	}
	expiry := now.Add(time.Duration(seconds) * time.Second).UTC()
	if err := validateMaxExpire(expiry, now, maxHours); err != nil {
		return nil, err
	}
	return &expiry, nil
}

func expiryFromString(raw string, now time.Time, maxHours int) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, errors.New("invalid expires_at, must be RFC3339")
	}
	parsed = parsed.UTC()
	if !parsed.After(now) {
		return nil, errors.New("expires_at must be in the future")
	}
	if err := validateMaxExpire(parsed, now, maxHours); err != nil {
		return nil, err
	}
	return &parsed, nil
}

func validateMaxExpire(expiry, now time.Time, maxHours int) error {
	if maxHours <= 0 {
		return nil
	}
	if expiry.After(now.Add(time.Duration(maxHours) * time.Hour)) {
		return fmt.Errorf("expiration exceeds maximum allowed duration of %d hours", maxHours)
	}
	return nil
}

func buildShortURL(c *gin.Context, code string) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	} else {
		proto := c.GetHeader("X-Forwarded-Proto")
		if idx := strings.Index(proto, ","); idx >= 0 {
			proto = proto[:idx]
		}
		if strings.EqualFold(strings.TrimSpace(proto), "https") {
			scheme = "https"
		}
	}
	return scheme + "://" + c.Request.Host + "/" + code
}

func userIDValue(id *uint64) interface{} {
	if id == nil {
		return nil
	}
	return *id
}
