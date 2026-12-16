package config

import (
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	Database  DatabaseConfig  `mapstructure:"database"`
	ShortURL  ShortURLConfig  `mapstructure:"shorturl"`
	Page      PageConfig      `mapstructure:"page"`
	Beian     BeianConfig     `mapstructure:"beian"`
	Auth      AuthConfig      `mapstructure:"auth"`
	SMTP      SMTPConfig      `mapstructure:"smtp"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
}

type ServerConfig struct {
	Host           string   `mapstructure:"host"`
	Port           int      `mapstructure:"port"`
	PublicURL      string   `mapstructure:"public_url"`
	TrustedProxies []string `mapstructure:"trusted_proxies"`
}

type DatabaseConfig struct {
	Type     string `mapstructure:"type"`
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DBName   string `mapstructure:"dbname"`
	Path     string `mapstructure:"path"`
}

type ShortURLConfig struct {
	Length         int `mapstructure:"length"`
	NodeID         int `mapstructure:"node_id"`
	MaxExpireHours int `mapstructure:"max_expire_hours"`
}

type PageConfig struct {
	Title string `mapstructure:"title"`
}

type BeianConfig struct {
	MIIT string `mapstructure:"miit"`
	MPS  string `mapstructure:"mps"`
}

type AuthConfig struct {
	RequireLoginForShorten    bool           `mapstructure:"require_login_for_shorten"`
	AllowRegistration         bool           `mapstructure:"allow_registration"`
	RequireEmailVerification  bool           `mapstructure:"require_email_verification"`
	SessionTTLHours           int            `mapstructure:"session_ttl_hours"`
	MaxLoginAttempts          int            `mapstructure:"max_login_attempts"`
	LockoutDurationMinutes    int            `mapstructure:"lockout_duration_minutes"`
	EmailVerificationTTLHours int            `mapstructure:"email_verification_ttl_hours"`
	PasswordResetTTLMinutes   int            `mapstructure:"password_reset_ttl_minutes"`
	Keycloak                  KeycloakConfig `mapstructure:"keycloak"`
}

type KeycloakConfig struct {
	Enabled      bool   `mapstructure:"enabled"`
	Issuer       string `mapstructure:"issuer"`
	ClientID     string `mapstructure:"client_id"`
	ClientSecret string `mapstructure:"client_secret"`
	RedirectURL  string `mapstructure:"redirect_url"`
	Scopes       string `mapstructure:"scopes"`
}

type SMTPConfig struct {
	Host        string `mapstructure:"host"`
	Port        int    `mapstructure:"port"`
	Username    string `mapstructure:"username"`
	Password    string `mapstructure:"password"`
	From        string `mapstructure:"from"`
	ImplicitTLS bool   `mapstructure:"implicit_tls"`
}

type RateLimitConfig struct {
	Enabled           bool `mapstructure:"enabled"`
	WindowSeconds     int  `mapstructure:"window_seconds"`
	ShortenPerMinute  int  `mapstructure:"shorten_per_minute"`
	LoginPerMinute    int  `mapstructure:"login_per_minute"`
	RegisterPerMinute int  `mapstructure:"register_per_minute"`
	PasswordPerMinute int  `mapstructure:"password_per_minute"`
	EmailPerMinute    int  `mapstructure:"email_per_minute"`
}

func Load() (*Config, error) {
	cfg := &Config{}
	if err := viper.Unmarshal(cfg); err != nil {
		return nil, err
	}

	cfg.validate()

	return cfg, nil
}

func (c *Config) validate() {
	if c.Database.Port == 0 {
		switch c.Database.Type {
		case "mysql":
			c.Database.Port = 3306
		case "postgres":
			c.Database.Port = 5432
		}
	}
	if c.ShortURL.Length < 7 {
		c.ShortURL.Length = 7
	}
	if c.ShortURL.NodeID < 0 {
		c.ShortURL.NodeID = 0
	}
	if c.ShortURL.NodeID > 15 {
		c.ShortURL.NodeID = 15
	}
	if c.ShortURL.MaxExpireHours < 0 {
		c.ShortURL.MaxExpireHours = 0
	}
	if c.Auth.SessionTTLHours <= 0 {
		c.Auth.SessionTTLHours = 168
	}
	if c.Auth.MaxLoginAttempts < 0 {
		c.Auth.MaxLoginAttempts = 0
	}
	if c.Auth.LockoutDurationMinutes <= 0 {
		c.Auth.LockoutDurationMinutes = 15
	}
	if c.Auth.EmailVerificationTTLHours <= 0 {
		c.Auth.EmailVerificationTTLHours = 24
	}
	if c.Auth.PasswordResetTTLMinutes <= 0 {
		c.Auth.PasswordResetTTLMinutes = 60
	}
	if strings.TrimSpace(c.Auth.Keycloak.Scopes) == "" {
		c.Auth.Keycloak.Scopes = "openid profile email"
	}
	if c.SMTP.Port <= 0 {
		c.SMTP.Port = 587
	}
	if c.RateLimit.WindowSeconds <= 0 {
		c.RateLimit.WindowSeconds = 60
	}
	if c.RateLimit.ShortenPerMinute <= 0 {
		c.RateLimit.ShortenPerMinute = 60
	}
	if c.RateLimit.LoginPerMinute <= 0 {
		c.RateLimit.LoginPerMinute = 10
	}
	if c.RateLimit.RegisterPerMinute <= 0 {
		c.RateLimit.RegisterPerMinute = 10
	}
	if c.RateLimit.PasswordPerMinute <= 0 {
		c.RateLimit.PasswordPerMinute = 5
	}
	if c.RateLimit.EmailPerMinute <= 0 {
		c.RateLimit.EmailPerMinute = 5
	}
}
