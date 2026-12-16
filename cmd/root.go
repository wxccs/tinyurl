package cmd

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/wxccs/tinyurl/app/Routes"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/cleanup"
	"github.com/wxccs/tinyurl/internal/config"
	"github.com/wxccs/tinyurl/internal/database"
	"github.com/wxccs/tinyurl/internal/mailer"
	"github.com/wxccs/tinyurl/internal/shortid"
)

var cfgFile string
var listenAddr string
var listenPort int
var logLevel int
var logFile string

var rootCmd = &cobra.Command{
	Use:   "tinyurl",
	Short: "A short URL generator service",
	Run: func(cmd *cobra.Command, args []string) {
		runServer()
	},
	Version: global.Version,
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", "", "config file (default is $HOME/.config/tinyurl/config.yaml)")
	rootCmd.PersistentFlags().StringVarP(&listenAddr, "listen-address", "l", "127.0.0.1", "server listen address")
	rootCmd.PersistentFlags().IntVarP(&listenPort, "listen-port", "p", 8080, "server listen port")
	rootCmd.PersistentFlags().IntVar(&logLevel, "log-level", 3, "log level (0=Panic, 1=Fatal, 2=Error, 3=Warn, 4=Info, 5=Debug, 6=Trace)")
	rootCmd.PersistentFlags().StringVar(&logFile, "log-file", "", "log file path (default empty, logs to stdout only)")
	_ = viper.BindPFlag("server.host", rootCmd.PersistentFlags().Lookup("listen-address"))
	_ = viper.BindPFlag("server.port", rootCmd.PersistentFlags().Lookup("listen-port"))
	_ = viper.BindPFlag("log.level", rootCmd.PersistentFlags().Lookup("log-level"))
	_ = viper.BindPFlag("log.file", rootCmd.PersistentFlags().Lookup("log-file"))
	rootCmd.SetVersionTemplate(fmt.Sprintf(`{{with .Name}}{{printf "%%s version information: " .}}{{end}}
   {{printf "Version:    %%s" .Version}}
   Build Time:          %s
   Git Revision:        %s
   Go version:          %s
   OS/Arch:                     %s/%s
`, global.BuildTime, global.GitCommit, runtime.Version(), runtime.GOOS, runtime.GOARCH))
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		viper.AddConfigPath(fmt.Sprintf("%s%c.config%ctinyurl", home, os.PathSeparator, os.PathSeparator))
		viper.AddConfigPath("/etc/tinyurl")
		viper.AddConfigPath("/usr/etc/tinyurl")
		viper.AddConfigPath("/usr/local/etc/tinyurl")
		viper.AddConfigPath(".")
		viper.SetConfigType("yaml")
		viper.SetConfigName("config")
	}

	viper.AutomaticEnv()
	viper.SetEnvPrefix("TU")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))

	viper.SetDefault("server.host", "127.0.0.1")
	viper.SetDefault("server.port", 8080)
	viper.SetDefault("server.public_url", "")
	viper.SetDefault("server.trusted_proxies", []string{})
	viper.SetDefault("database.type", "sqlite")
	viper.SetDefault("database.host", "")
	viper.SetDefault("database.port", 0)
	viper.SetDefault("database.user", "")
	viper.SetDefault("database.password", "")
	viper.SetDefault("database.dbname", "tinyurl")
	viper.SetDefault("database.path", "data/tinyurl.db")
	viper.SetDefault("shorturl.length", 7)
	viper.SetDefault("shorturl.node_id", 0)
	viper.SetDefault("shorturl.max_expire_hours", 0)
	viper.SetDefault("auth.require_login_for_shorten", false)
	viper.SetDefault("auth.allow_registration", true)
	viper.SetDefault("auth.require_email_verification", false)
	viper.SetDefault("auth.session_ttl_hours", 168)
	viper.SetDefault("auth.max_login_attempts", 5)
	viper.SetDefault("auth.lockout_duration_minutes", 15)
	viper.SetDefault("auth.email_verification_ttl_hours", 24)
	viper.SetDefault("auth.password_reset_ttl_minutes", 60)
	viper.SetDefault("auth.keycloak.enabled", false)
	viper.SetDefault("auth.keycloak.issuer", "")
	viper.SetDefault("auth.keycloak.client_id", "")
	viper.SetDefault("auth.keycloak.client_secret", "")
	viper.SetDefault("auth.keycloak.redirect_url", "")
	viper.SetDefault("auth.keycloak.scopes", "openid profile email")
	viper.SetDefault("smtp.host", "")
	viper.SetDefault("smtp.port", 587)
	viper.SetDefault("smtp.username", "")
	viper.SetDefault("smtp.password", "")
	viper.SetDefault("smtp.from", "")
	viper.SetDefault("smtp.implicit_tls", false)
	viper.SetDefault("rate_limit.enabled", true)
	viper.SetDefault("rate_limit.window_seconds", 60)
	viper.SetDefault("rate_limit.shorten_per_minute", 60)
	viper.SetDefault("rate_limit.login_per_minute", 10)
	viper.SetDefault("rate_limit.register_per_minute", 10)
	viper.SetDefault("rate_limit.password_per_minute", 5)
	viper.SetDefault("rate_limit.email_per_minute", 5)
	viper.SetDefault("page.title", "TinyURL - Short URL Generator")
	viper.SetDefault("beian.miit", "")
	viper.SetDefault("beian.mps", "")
	viper.SetDefault("log.level", 3)
	viper.SetDefault("log.file", "")

	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	}
}

func runServer() {
	global.LogLevel = logLevel
	global.LogFile = logFile
	global.InitLogger()
	global.Log.WithField("func", "cmd.runServer").Info("initializing tinyurl service")

	cfg, err := config.Load()
	if err != nil {
		global.Log.WithField("func", "cmd.runServer").WithError(err).Fatal("failed to load config")
	}
	global.Config = cfg

	db, err := database.Init(&cfg.Database)
	if err != nil {
		global.Log.WithField("func", "cmd.runServer").WithError(err).Fatal("failed to init database")
	}
	global.DB = db
	global.Log.WithField("func", "cmd.runServer").WithField("type", cfg.Database.Type).Info("database initialized")

	global.Generator = shortid.NewGenerator(cfg.ShortURL.NodeID, cfg.ShortURL.Length)
	global.Log.WithField("func", "cmd.runServer").WithField("length", cfg.ShortURL.Length).Info("short id generator initialized")

	smtpCfg := mailer.Config{
		Host:        cfg.SMTP.Host,
		Port:        cfg.SMTP.Port,
		Username:    cfg.SMTP.Username,
		Password:    cfg.SMTP.Password,
		From:        cfg.SMTP.From,
		ImplicitTLS: cfg.SMTP.ImplicitTLS,
	}
	if mailer.IsConfigured(smtpCfg) {
		global.Mailer = mailer.NewSMTP(smtpCfg)
	} else {
		global.Mailer = nil
		if cfg.Auth.RequireEmailVerification {
			global.Log.WithField("func", "cmd.runServer").Warn("email verification is required but smtp is not configured")
		}
	}

	global.Log.WithField("func", "cmd.runServer").
		WithField("require_login_for_shorten", cfg.Auth.RequireLoginForShorten).
		WithField("allow_registration", cfg.Auth.AllowRegistration).
		WithField("keycloak_enabled", cfg.Auth.Keycloak.Enabled).
		Info("auth configured")

	cleanupCtx, cancelCleanup := context.WithCancel(context.Background())
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		cleanup.Start(cleanupCtx, db, time.Hour)
	}()

	if global.LogLevel < 5 {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	if len(cfg.Server.TrustedProxies) > 0 {
		if err := r.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
			global.Log.WithField("func", "cmd.runServer").WithError(err).Warn("invalid trusted_proxies configuration, ignoring forwarded headers")
			_ = r.SetTrustedProxies(nil)
		}
	} else {
		_ = r.SetTrustedProxies(nil)
	}
	r.Use(gin.Logger(), gin.Recovery())

	Routes.Setup(r, global.StaticFS)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		global.Log.WithField("func", "cmd.runServer").WithField("addr", addr).Info("server starting")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			global.Log.WithField("func", "cmd.runServer").WithError(err).Fatal("server failed")
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	global.Log.WithField("func", "cmd.runServer").Info("shutting down server")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		global.Log.WithField("func", "cmd.runServer").WithError(err).Error("server forced to shutdown")
	}

	cancelCleanup()
	<-cleanupDone

	sqlDB, err := db.DB()
	if err == nil && sqlDB != nil {
		if closeErr := sqlDB.Close(); closeErr != nil {
			global.Log.WithField("func", "cmd.runServer").WithError(closeErr).Warn("failed to close database")
		}
	}

	global.Log.WithField("func", "cmd.runServer").Info("server exited")
}
