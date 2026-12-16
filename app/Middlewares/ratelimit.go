package Middlewares

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/wxccs/tinyurl/app/Controllers"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/ratelimit"
)

func RateLimit(limiter *ratelimit.Limiter, scope string, limit int) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil || limit <= 0 {
			c.Next()
			return
		}
		key := scope + ":" + c.ClientIP()
		allowed, retryAfter := limiter.Allow(key, limit)
		if !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			c.Header("Retry-After", strconv.Itoa(seconds))
			global.Log.WithField("func", "app.Middlewares.RateLimit").
				WithField("scope", scope).
				WithField("ip", c.ClientIP()).
				WithField("limit", limit).
				Warn("rate limit exceeded")
			Controllers.NewResponse(Controllers.RESPONSE_TOO_MANY_REQUESTS, "too many requests, please try again later", nil).
				ResponseJson(http.StatusTooManyRequests, c)
			c.Abort()
			return
		}
		c.Next()
	}
}
