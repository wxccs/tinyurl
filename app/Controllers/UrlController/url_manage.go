package UrlController

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Controllers"
	"github.com/wxccs/tinyurl/app/Middlewares"
	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
)

type UpdateRequest struct {
	OriginalURL *string `json:"original_url"`
	ExpiresIn   *int64  `json:"expires_in"`
	ExpiresAt   *string `json:"expires_at"`
}

type ManagedUrl struct {
	ShortCode   string     `json:"short_code"`
	ShortUrl    string     `json:"short_url"`
	OriginalUrl string     `json:"original_url"`
	ExpiresAt   *time.Time `json:"expires_at"`
	Banned      bool       `json:"banned"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type ListResponse struct {
	Urls []ManagedUrl `json:"urls"`
}

func List(c *gin.Context) {
	funcName := "app.Controllers.UrlController.List"

	user := Middlewares.GetCurrentUser(c)
	if user == nil {
		global.Log.WithField("func", funcName).Warn("login required")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	var urls []Models.Url
	if result := global.DB.Where("user_id = ?", user.ID).Order("created_at DESC").Find(&urls); result.Error != nil {
		global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithError(result.Error).Error("failed to list short urls")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to list short urls", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	now := time.Now().UTC()
	items := make([]ManagedUrl, 0, len(urls))
	for i := range urls {
		if urls[i].IsExpired(now) {
			continue
		}
		items = append(items, buildManagedURL(c, &urls[i]))
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("count", len(items)).Debug("short urls listed")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", ListResponse{Urls: items}).ResponseJson(http.StatusOK, c)
}

func Update(c *gin.Context) {
	funcName := "app.Controllers.UrlController.Update"

	user := Middlewares.GetCurrentUser(c)
	if user == nil {
		global.Log.WithField("func", funcName).Warn("login required")
		Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
		return
	}

	code := c.Param("code")
	if !base62Regex.MatchString(code) || len(code) != global.Config.ShortURL.Length {
		global.Log.WithField("func", funcName).WithField("code", code).Warn("invalid short code format")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid short url", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	var req UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		global.Log.WithField("func", funcName).Warn("invalid request body")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "invalid request body", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	var urlModel Models.Url
	result := global.DB.Where("short_code = ?", code).First(&urlModel)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("code", code).Warn("short url not found")
			Controllers.NewResponse(Controllers.RESPONSE_NOT_FOUND, "short url not found", nil).ResponseJson(http.StatusNotFound, c)
			return
		}
		global.Log.WithField("func", funcName).WithField("code", code).WithError(result.Error).Error("failed to query short url")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to update short url", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	if urlModel.UserID == nil || *urlModel.UserID != user.ID {
		global.Log.WithField("func", funcName).WithField("code", code).WithField("user_id", user.ID).Warn("attempt to update short url of another user")
		Controllers.NewResponse(Controllers.RESPONSE_NOT_FOUND, "short url not found", nil).ResponseJson(http.StatusNotFound, c)
		return
	}

	if urlModel.Banned {
		global.Log.WithField("func", funcName).WithField("code", code).Warn("attempt to update banned short url")
		Controllers.NewResponse(Controllers.RESPONSE_FORBIDDEN, "short url is banned", nil).ResponseJson(http.StatusForbidden, c)
		return
	}

	now := time.Now().UTC()
	if urlModel.IsExpired(now) {
		if err := global.DB.Delete(&urlModel).Error; err != nil {
			global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Warn("failed to delete expired short url")
		}
		Controllers.NewResponse(Controllers.RESPONSE_NOT_FOUND, "short url expired", nil).ResponseJson(http.StatusGone, c)
		return
	}

	updates := map[string]interface{}{}
	if req.OriginalURL != nil {
		raw := strings.TrimSpace(*req.OriginalURL)
		if _, err := validateHTTPURL(raw); err != nil {
			global.Log.WithField("func", funcName).WithField("code", code).Warn("invalid original url")
			Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
			return
		}
		updates["original_url"] = raw
	}

	newExpiry, updateExpiry, err := resolveUpdateExpires(req, now, global.Config.ShortURL.MaxExpireHours)
	if err != nil {
		global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Warn("invalid expiration")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, err.Error(), nil).ResponseJson(http.StatusBadRequest, c)
		return
	}
	if updateExpiry {
		if newExpiry == nil {
			updates["expires_at"] = nil
		} else {
			updates["expires_at"] = *newExpiry
		}
	}

	if len(updates) == 0 {
		global.Log.WithField("func", funcName).WithField("code", code).Warn("no fields to update")
		Controllers.NewResponse(Controllers.RESPONSE_PARAMETERS_ERROR, "no fields to update", nil).ResponseJson(http.StatusBadRequest, c)
		return
	}

	if err := global.DB.Model(&urlModel).Updates(updates).Error; err != nil {
		global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Error("failed to update short url")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to update short url", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	if err := global.DB.Where("short_code = ?", code).First(&urlModel).Error; err != nil {
		global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Error("failed to reload short url")
		Controllers.NewResponse(Controllers.RESPONSE_DATABASE_ERROR, "failed to update short url", nil).ResponseJson(http.StatusInternalServerError, c)
		return
	}

	global.Log.WithField("func", funcName).WithField("code", code).WithField("user_id", user.ID).Info("short url updated")
	Controllers.NewResponse(Controllers.RESPONSE_OK, "success", buildManagedURL(c, &urlModel)).ResponseJson(http.StatusOK, c)
}

func buildManagedURL(c *gin.Context, urlModel *Models.Url) ManagedUrl {
	return ManagedUrl{
		ShortCode:   urlModel.ShortCode,
		ShortUrl:    buildShortURL(c, urlModel.ShortCode),
		OriginalUrl: urlModel.OriginalUrl,
		ExpiresAt:   urlModel.ExpiresAt,
		Banned:      urlModel.Banned,
		CreatedAt:   urlModel.CreatedAt,
		UpdatedAt:   urlModel.UpdatedAt,
	}
}
