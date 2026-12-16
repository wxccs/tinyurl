package Middlewares

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Controllers"
	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/auth"
)

const ContextUserKey = "currentUser"

func OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		funcName := "app.Middlewares.OptionalAuth"

		token, err := c.Cookie(auth.CookieName)
		if err != nil || token == "" {
			c.Next()
			return
		}

		tokenHash := auth.HashToken(token)
		var session Models.Session
		result := global.DB.Where("token_hash = ?", tokenHash).First(&session)
		if result.Error != nil {
			if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
				global.Log.WithField("func", funcName).WithError(result.Error).Error("failed to query session")
			}
			c.Next()
			return
		}

		now := time.Now().UTC()
		if !session.ExpiresAt.After(now) {
			if err := global.DB.Delete(&session).Error; err != nil {
				global.Log.WithField("func", funcName).WithError(err).Warn("failed to delete expired session")
			}
			c.Next()
			return
		}

		var user Models.User
		result = global.DB.First(&user, session.UserID)
		if result.Error != nil {
			if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
				global.Log.WithField("func", funcName).WithError(result.Error).Error("failed to query session user")
			}
			c.Next()
			return
		}

		if user.Banned {
			global.Log.WithField("func", funcName).WithField("user_id", user.ID).Warn("rejected session of banned user")
			if err := global.DB.Delete(&session).Error; err != nil {
				global.Log.WithField("func", funcName).WithError(err).Warn("failed to delete session of banned user")
			}
			c.Next()
			return
		}

		c.Set(ContextUserKey, &user)
		c.Next()
	}
}

func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		funcName := "app.Middlewares.RequireAuth"
		if GetCurrentUser(c) == nil {
			global.Log.WithField("func", funcName).WithField("path", c.Request.URL.Path).Warn("authentication required")
			Controllers.NewResponse(Controllers.RESPONSE_UNAUTHORIZED, "login required", nil).ResponseJson(http.StatusUnauthorized, c)
			c.Abort()
			return
		}
		c.Next()
	}
}

func GetCurrentUser(c *gin.Context) *Models.User {
	value, ok := c.Get(ContextUserKey)
	if !ok {
		return nil
	}
	user, ok := value.(*Models.User)
	if !ok {
		return nil
	}
	return user
}
