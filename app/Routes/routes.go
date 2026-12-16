package Routes

import (
	"io/fs"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wxccs/tinyurl/app/Controllers/AuthController"
	"github.com/wxccs/tinyurl/app/Controllers/PageController"
	"github.com/wxccs/tinyurl/app/Controllers/UrlController"
	"github.com/wxccs/tinyurl/app/Middlewares"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/config"
	"github.com/wxccs/tinyurl/internal/ratelimit"
)

func Setup(r *gin.Engine, staticFS fs.FS) {
	r.Use(Middlewares.CORS())

	var rateCfg config.RateLimitConfig
	if global.Config != nil {
		rateCfg = global.Config.RateLimit
	}
	var limiter *ratelimit.Limiter
	if rateCfg.Enabled {
		limiter = ratelimit.New(time.Duration(rateCfg.WindowSeconds) * time.Second)
	}

	PageController.SetStaticFS(staticFS)

	r.GET("/", PageController.ServeIndex)

	if staticFS != nil {
		assetsFS, err := fs.Sub(staticFS, "assets")
		if err == nil {
			r.StaticFS("/assets", http.FS(assetsFS))
		}

		// Register static files in dist root (e.g. favicon.svg, beian_logo.png)
		// before /:code so they take priority over the param route
		entries, err := fs.ReadDir(staticFS, ".")
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				name := entry.Name()
				filePath := name
				r.GET("/"+name, func(c *gin.Context) {
					data, err := fs.ReadFile(staticFS, filePath)
					if err != nil {
						c.String(http.StatusInternalServerError, "failed to read file")
						return
					}
					c.Data(http.StatusOK, mimeByExt(name), data)
				})
			}
		}

		r.NoRoute(func(c *gin.Context) {
			c.String(http.StatusNotFound, "not found")
		})
	}

	api := r.Group("/api")
	api.Use(Middlewares.OptionalAuth())
	api.POST("/shorten", Middlewares.RateLimit(limiter, "shorten", rateCfg.ShortenPerMinute), UrlController.Shorten)
	api.GET("/config", PageController.GetPublicConfig)
	api.POST("/auth/register", Middlewares.RateLimit(limiter, "register", rateCfg.RegisterPerMinute), AuthController.Register)
	api.POST("/auth/login", Middlewares.RateLimit(limiter, "login", rateCfg.LoginPerMinute), AuthController.Login)
	api.POST("/auth/logout", AuthController.Logout)
	api.GET("/auth/me", Middlewares.RequireAuth(), AuthController.Me)
	api.POST("/auth/email/verify", Middlewares.RateLimit(limiter, "email", rateCfg.EmailPerMinute), AuthController.VerifyEmail)
	api.POST("/auth/email/resend", Middlewares.RateLimit(limiter, "email", rateCfg.EmailPerMinute), AuthController.ResendVerification)
	api.POST("/auth/password/forgot", Middlewares.RateLimit(limiter, "password", rateCfg.PasswordPerMinute), AuthController.ForgotPassword)
	api.POST("/auth/password/reset", Middlewares.RateLimit(limiter, "password", rateCfg.PasswordPerMinute), AuthController.ResetPassword)
	api.POST("/auth/password/change", Middlewares.RateLimit(limiter, "password", rateCfg.PasswordPerMinute), Middlewares.RequireAuth(), AuthController.ChangePassword)
	api.PUT("/auth/preferences", Middlewares.RequireAuth(), AuthController.UpdatePreferences)
	api.GET("/auth/keycloak/login", Middlewares.RateLimit(limiter, "login", rateCfg.LoginPerMinute), AuthController.KeycloakLogin)
	api.GET("/auth/keycloak/callback", AuthController.KeycloakCallback)
	api.GET("/auth/keycloak/link", Middlewares.RequireAuth(), AuthController.KeycloakLink)
	api.GET("/auth/keycloak/pending", AuthController.KeycloakPending)
	api.POST("/auth/keycloak/bind", AuthController.KeycloakBind)
	api.POST("/auth/keycloak/unlink", Middlewares.RequireAuth(), AuthController.KeycloakUnlink)
	api.GET("/urls", Middlewares.RequireAuth(), UrlController.List)
	api.PUT("/urls/:code", Middlewares.RequireAuth(), UrlController.Update)

	r.GET("/:code", UrlController.Redirect)
}

func mimeByExt(name string) string {
	switch {
	case len(name) >= 4 && name[len(name)-4:] == ".png":
		return "image/png"
	case len(name) >= 4 && name[len(name)-4:] == ".svg":
		return "image/svg+xml"
	case len(name) >= 4 && name[len(name)-4:] == ".ico":
		return "image/x-icon"
	case len(name) >= 5 && name[len(name)-5:] == ".json":
		return "application/json"
	case len(name) >= 5 && name[len(name)-5:] == ".html":
		return "text/html; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
