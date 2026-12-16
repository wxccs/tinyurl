package Routes_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/auth"
	"github.com/wxccs/tinyurl/internal/config"
	"github.com/wxccs/tinyurl/internal/mailer"
)

type sentEmail struct {
	To      string
	Subject string
	Body    string
}

type fakeMailer struct {
	mu   sync.Mutex
	sent []sentEmail
}

func (f *fakeMailer) Send(_ context.Context, msg mailer.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentEmail{To: msg.To, Subject: msg.Subject, Body: msg.Body})
	return nil
}

func (f *fakeMailer) messages() []sentEmail {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]sentEmail, len(f.sent))
	copy(out, f.sent)
	return out
}

func (f *fakeMailer) last(t *testing.T) sentEmail {
	t.Helper()
	msgs := f.messages()
	if len(msgs) == 0 {
		t.Fatal("expected at least one email to be sent")
	}
	return msgs[len(msgs)-1]
}

type profileUser struct {
	ID             uint64 `json:"id"`
	Username       string `json:"username"`
	Email          string `json:"email"`
	EmailVerified  bool   `json:"email_verified"`
	Language       string `json:"language"`
	Banned         bool   `json:"banned"`
	KeycloakLinked bool   `json:"keycloak_linked"`
	HasPassword    bool   `json:"has_password"`
}

type profileConfig struct {
	Title                    string `json:"title"`
	RequireLogin             bool   `json:"require_login"`
	AllowRegistration        bool   `json:"allow_registration"`
	RequireEmailVerification bool   `json:"require_email_verification"`
	EmailEnabled             bool   `json:"email_enabled"`
	KeycloakEnabled          bool   `json:"keycloak_enabled"`
}

func extractLinkToken(t *testing.T, body, param string) string {
	t.Helper()
	re := regexp.MustCompile(regexp.QuoteMeta(param) + `=([A-Za-z0-9]+)`)
	m := re.FindStringSubmatch(body)
	if len(m) != 2 {
		t.Fatalf("token %q not found in email body: %q", param, body)
	}
	return m[1]
}

func TestRateLimitLoginAndShorten(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.RateLimit = config.RateLimitConfig{
			Enabled:           true,
			WindowSeconds:     60,
			ShortenPerMinute:  1,
			LoginPerMinute:    2,
			RegisterPerMinute: 10,
			PasswordPerMinute: 5,
			EmailPerMinute:    5,
		}
	})

	status1, _ := e.login("ghost", "wrongpass")
	status2, _ := e.login("ghost", "wrongpass")
	if status1 != http.StatusUnauthorized || status2 != http.StatusUnauthorized {
		t.Fatalf("first login statuses = %d, %d, want 401, 401", status1, status2)
	}

	httpResp, raw := e.request("POST", "/api/auth/login", map[string]any{
		"username": "ghost",
		"password": "wrongpass",
	})
	if httpResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("third login status = %d, want 429", httpResp.StatusCode)
	}
	if httpResp.Header.Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on rate limit response")
	}
	var rateResp apiResp
	if err := json.Unmarshal(raw, &rateResp); err != nil {
		t.Fatalf("failed to decode rate limit response: %v", err)
	}
	if rateResp.Code != 8 {
		t.Fatalf("rate limit response code = %d, want 8", rateResp.Code)
	}

	status, resp := e.shorten("https://example.com/rate-limit-1", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("first shorten status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	status, resp = e.shorten("https://example.com/rate-limit-2", nil)
	if status != http.StatusTooManyRequests || resp.Code != 8 {
		t.Fatalf("second shorten status=%d code=%d, want 429/8", status, resp.Code)
	}
}

func TestAccountLockoutAndRecovery(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.MaxLoginAttempts = 3
		cfg.Auth.LockoutDurationMinutes = 15
	})

	status, resp := e.register("alice", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}

	for i := 0; i < 2; i++ {
		status, resp = e.login("alice", "wrongpass")
		if status != http.StatusUnauthorized || resp.Code != 6 {
			t.Fatalf("wrong password attempt %d status=%d code=%d, want 401/6", i+1, status, resp.Code)
		}
	}
	httpResp, raw := e.request("POST", "/api/auth/login", map[string]any{
		"username": "alice",
		"password": "wrongpass",
	})
	if httpResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("locking attempt status = %d, want 429", httpResp.StatusCode)
	}
	if httpResp.Header.Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header when account locks")
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("failed to decode lockout response: %v", err)
	}
	if resp.Code != 8 {
		t.Fatalf("lockout response code = %d, want 8", resp.Code)
	}

	status, resp = e.login("alice", "password123")
	if status != http.StatusTooManyRequests || resp.Code != 8 {
		t.Fatalf("correct password while locked status=%d code=%d, want 429/8", status, resp.Code)
	}

	var user Models.User
	if err := e.db.Where("username = ?", "alice").First(&user).Error; err != nil {
		t.Fatalf("failed to query user: %v", err)
	}
	if user.LockedUntil == nil || !user.LockedUntil.After(time.Now().UTC()) {
		t.Fatalf("locked_until = %v, want future time", user.LockedUntil)
	}

	past := time.Now().UTC().Add(-time.Minute)
	if err := e.db.Model(&Models.User{}).Where("id = ?", user.ID).Update("locked_until", past).Error; err != nil {
		t.Fatalf("failed to expire lockout: %v", err)
	}
	status, resp = e.login("alice", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("login after lock expiry status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	var reloaded Models.User
	if err := e.db.Where("id = ?", user.ID).First(&reloaded).Error; err != nil {
		t.Fatalf("failed to reload user: %v", err)
	}
	if reloaded.FailedLoginAttempts != 0 || reloaded.LockedUntil != nil {
		t.Fatalf("lockout state not cleared after successful login: attempts=%d locked=%v", reloaded.FailedLoginAttempts, reloaded.LockedUntil)
	}
}

func TestChangePasswordInvalidatesSessions(t *testing.T) {
	e := newTestEnv(t, nil)

	status, resp := e.register("alice", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	serverURL, err := url.Parse(e.server.URL)
	if err != nil {
		t.Fatalf("failed to parse server url: %v", err)
	}
	cookies := e.client.Jar.Cookies(serverURL)
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after register")
	}
	oldCookie := cookies[0]

	status, resp = e.do("POST", "/api/auth/password/change", map[string]any{
		"current_password": "wrongpass",
		"new_password":     "newpassword123",
	})
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("wrong current password status=%d code=%d, want 401/6", status, resp.Code)
	}

	status, resp = e.do("POST", "/api/auth/password/change", map[string]any{
		"current_password": "password123",
		"new_password":     "short",
	})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("short new password status=%d code=%d, want 400/3", status, resp.Code)
	}

	status, resp = e.do("POST", "/api/auth/password/change", map[string]any{
		"current_password": "password123",
		"new_password":     "newpassword123",
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("change password status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	changed := decodeData[profileUser](t, resp)
	if changed.ID == 0 || !changed.HasPassword {
		t.Fatalf("unexpected changed user: %+v", changed)
	}

	// Old cookie session was revoked.
	req, err := http.NewRequest("GET", e.server.URL+"/api/auth/me", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.AddCookie(oldCookie)
	rawResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("old session request failed: %v", err)
	}
	rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session status = %d, want 401", rawResp.StatusCode)
	}

	// The response issued a fresh valid session.
	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("me after password change status=%d code=%d, want 200", status, resp.Code)
	}

	e.do("POST", "/api/auth/logout", nil)
	status, resp = e.login("alice", "password123")
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("old password login status=%d code=%d, want 401/6", status, resp.Code)
	}
	status, resp = e.login("alice", "newpassword123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("new password login status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
}

func TestEmailVerificationFlow(t *testing.T) {
	e := newTestEnv(t, nil)
	fm := &fakeMailer{}
	global.Mailer = fm

	status, resp := e.do("POST", "/api/auth/register", map[string]any{
		"username": "alice",
		"password": "password123",
		"email":    "Alice@Example.COM",
		"language": "zh",
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	user := decodeData[profileUser](t, resp)
	if user.Email != "alice@example.com" || user.EmailVerified || user.Language != "zh" {
		t.Fatalf("unexpected registered user: %+v", user)
	}
	if !user.HasPassword {
		t.Fatal("expected local password to be set")
	}

	msg := fm.last(t)
	if msg.To != "alice@example.com" {
		t.Fatalf("email to = %q, want alice@example.com", msg.To)
	}
	if msg.Subject != "验证你的 TinyURL 邮箱地址" {
		t.Fatalf("unexpected zh subject: %q", msg.Subject)
	}
	if !strings.Contains(msg.Body, "verify_email=") {
		t.Fatalf("email body missing verify link: %q", msg.Body)
	}
	token := extractLinkToken(t, msg.Body, "verify_email")

	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me after register status=%d", status)
	}

	status, resp = e.do("POST", "/api/auth/email/verify", map[string]any{"token": "bad-token"})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("invalid token verify status=%d code=%d, want 400/3", status, resp.Code)
	}
	status, resp = e.do("POST", "/api/auth/email/verify", map[string]any{"token": token})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("verify email status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	verified := decodeData[profileUser](t, resp)
	if !verified.EmailVerified {
		t.Fatalf("user email_verified = false after verification: %+v", verified)
	}
	status, resp = e.do("POST", "/api/auth/email/verify", map[string]any{"token": token})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("reused token verify status=%d code=%d, want 400/3", status, resp.Code)
	}

	var tokenCount int64
	if err := e.db.Model(&Models.EmailVerificationToken{}).Where("user_id = ?", user.ID).Count(&tokenCount).Error; err != nil {
		t.Fatalf("failed to count tokens: %v", err)
	}
	if tokenCount != 0 {
		t.Fatalf("email verification tokens remaining = %d, want 0", tokenCount)
	}

	status, resp = e.do("POST", "/api/auth/email/resend", nil)
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("resend when verified status=%d code=%d, want 400/3", status, resp.Code)
	}
}

func TestRequireEmailVerificationOnRegistrationAndLogin(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.RequireEmailVerification = true
	})
	fm := &fakeMailer{}
	global.Mailer = fm

	status, resp := e.do("POST", "/api/auth/register", map[string]any{
		"username": "alice",
		"password": "password123",
	})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("register without email status=%d code=%d, want 400/3", status, resp.Code)
	}

	status, resp = e.do("POST", "/api/auth/register", map[string]any{
		"username": "alice",
		"password": "password123",
		"email":    "alice@example.com",
		"language": "en",
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register with email status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	user := decodeData[profileUser](t, resp)
	if user.EmailVerified {
		t.Fatalf("newly registered user should be unverified: %+v", user)
	}

	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("me after pending-verification register status=%d code=%d, want 401/6", status, resp.Code)
	}

	status, resp = e.login("alice", "password123")
	if status != http.StatusForbidden || resp.Code != 7 {
		t.Fatalf("login before verification status=%d code=%d, want 403/7", status, resp.Code)
	}

	firstMsg := fm.last(t)
	firstToken := extractLinkToken(t, firstMsg.Body, "verify_email")
	if firstMsg.Subject != "Verify your TinyURL email address" {
		t.Fatalf("unexpected en subject: %q", firstMsg.Subject)
	}

	// Unauthenticated resend issues a new token and invalidates the previous one.
	beforeResend := len(fm.messages())
	status, resp = e.do("POST", "/api/auth/email/resend", map[string]any{"email": "alice@example.com"})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("unauthenticated resend status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	if len(fm.messages()) != beforeResend+1 {
		t.Fatalf("expected one email on resend, got %d", len(fm.messages())-beforeResend)
	}
	token := extractLinkToken(t, fm.last(t).Body, "verify_email")
	if token == firstToken {
		t.Fatal("resend should issue a new token")
	}
	status, resp = e.do("POST", "/api/auth/email/verify", map[string]any{"token": firstToken})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("old token after resend status=%d code=%d, want 400/3", status, resp.Code)
	}

	status, resp = e.do("POST", "/api/auth/email/verify", map[string]any{"token": token})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("verify email status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	status, resp = e.login("alice", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("login after verification status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
}

func TestPasswordResetFlow(t *testing.T) {
	e := newTestEnv(t, nil)
	fm := &fakeMailer{}
	global.Mailer = fm

	status, resp := e.do("POST", "/api/auth/register", map[string]any{
		"username": "alice",
		"password": "password123",
		"email":    "alice@example.com",
		"language": "en",
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	serverURL, err := url.Parse(e.server.URL)
	if err != nil {
		t.Fatalf("failed to parse server url: %v", err)
	}
	cookies := e.client.Jar.Cookies(serverURL)
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after register")
	}
	oldCookie := cookies[0]

	beforeForgot := len(fm.messages())
	status, resp = e.do("POST", "/api/auth/password/forgot", map[string]any{"email": "unknown@example.com"})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("forgot unknown email status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	if len(fm.messages()) != beforeForgot {
		t.Fatal("forgot password for unknown email must not send mail")
	}
	status, resp = e.do("POST", "/api/auth/password/forgot", map[string]any{"email": "not-an-email"})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("forgot invalid email status=%d code=%d, want 400/3", status, resp.Code)
	}

	status, resp = e.do("POST", "/api/auth/password/forgot", map[string]any{"email": "ALICE@example.com"})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("forgot known email status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	msg := fm.last(t)
	if msg.Subject != "Reset your TinyURL password" {
		t.Fatalf("unexpected reset subject: %q", msg.Subject)
	}
	token := extractLinkToken(t, msg.Body, "reset_password")

	status, resp = e.do("POST", "/api/auth/password/reset", map[string]any{
		"token":        token,
		"new_password": "short",
	})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("reset with short password status=%d code=%d, want 400/3", status, resp.Code)
	}
	status, resp = e.do("POST", "/api/auth/password/reset", map[string]any{
		"token":        "wrong-token",
		"new_password": "newpassword123",
	})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("reset with bad token status=%d code=%d, want 400/3", status, resp.Code)
	}

	status, resp = e.do("POST", "/api/auth/password/reset", map[string]any{
		"token":        token,
		"new_password": "newpassword123",
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("reset password status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}

	req, err := http.NewRequest("GET", e.server.URL+"/api/auth/me", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.AddCookie(oldCookie)
	rawResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("old session request failed: %v", err)
	}
	rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session after reset status=%d, want 401", rawResp.StatusCode)
	}

	status, resp = e.do("POST", "/api/auth/password/reset", map[string]any{
		"token":        token,
		"new_password": "anotherpass123",
	})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("reused reset token status=%d code=%d, want 400/3", status, resp.Code)
	}

	status, resp = e.login("alice", "password123")
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("old password login status=%d code=%d, want 401/6", status, resp.Code)
	}
	status, resp = e.login("alice", "newpassword123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("new password login status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
}

func TestLanguagePreferenceAndLocalizedEmails(t *testing.T) {
	e := newTestEnv(t, nil)
	fm := &fakeMailer{}
	global.Mailer = fm

	status, resp := e.do("POST", "/api/auth/register", map[string]any{
		"username": "alice",
		"password": "password123",
		"email":    "alice@example.com",
		"language": "en",
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	user := decodeData[profileUser](t, resp)
	if user.Language != "en" {
		t.Fatalf("registered language = %q, want en", user.Language)
	}
	if fm.last(t).Subject != "Verify your TinyURL email address" {
		t.Fatalf("expected English verification email, got %q", fm.last(t).Subject)
	}

	status, resp = e.do("PUT", "/api/auth/preferences", map[string]any{"language": "zh-Hant"})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("update preferences status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	updated := decodeData[profileUser](t, resp)
	if updated.Language != "zh-Hant" {
		t.Fatalf("updated language = %q, want zh-Hant", updated.Language)
	}
	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me status=%d", status)
	}
	me := decodeData[profileUser](t, resp)
	if me.Language != "zh-Hant" {
		t.Fatalf("me language = %q, want zh-Hant", me.Language)
	}

	status, resp = e.do("PUT", "/api/auth/preferences", map[string]any{"language": "xx"})
	if status != http.StatusBadRequest || resp.Code != 3 {
		t.Fatalf("invalid preference language status=%d code=%d, want 400/3", status, resp.Code)
	}

	// Resent verification email follows the updated preferred language.
	before := len(fm.messages())
	status, resp = e.do("POST", "/api/auth/email/resend", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("resend status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	if len(fm.messages()) != before+1 {
		t.Fatal("expected one verification email after resend")
	}
	if fm.last(t).Subject != "驗證你的 TinyURL 電子郵件地址" {
		t.Fatalf("unexpected localized resend subject: %q", fm.last(t).Subject)
	}

	e.do("POST", "/api/auth/logout", nil)
	status, resp = e.do("PUT", "/api/auth/preferences", map[string]any{"language": "zh"})
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("anonymous preferences status=%d code=%d, want 401/6", status, resp.Code)
	}
}

func TestEmailEndpointsWithoutMailer(t *testing.T) {
	e := newTestEnv(t, nil)

	status, resp := e.do("POST", "/api/auth/register", map[string]any{
		"username": "alice",
		"password": "password123",
		"email":    "alice@example.com",
	})
	if status != http.StatusServiceUnavailable || resp.Code != 5 {
		t.Fatalf("register with email without mailer status=%d code=%d, want 503/5", status, resp.Code)
	}
	var count int64
	if err := e.db.Model(&Models.User{}).Count(&count).Error; err != nil {
		t.Fatalf("failed to count users: %v", err)
	}
	if count != 0 {
		t.Fatalf("user count after failed email registration = %d, want 0", count)
	}

	status, resp = e.do("POST", "/api/auth/password/forgot", map[string]any{"email": "alice@example.com"})
	if status != http.StatusServiceUnavailable || resp.Code != 5 {
		t.Fatalf("forgot without mailer status=%d code=%d, want 503/5", status, resp.Code)
	}
}

func TestPublicConfigExposesEmailSettings(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.RequireEmailVerification = true
	})
	global.Mailer = &fakeMailer{}

	status, resp := e.do("GET", "/api/config", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("config status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	data := decodeData[profileConfig](t, resp)
	if !data.RequireEmailVerification || !data.EmailEnabled {
		t.Fatalf("unexpected public config: %+v", data)
	}
}

func TestRequireEmailVerificationAllowsAccountsWithoutEmail(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.RequireEmailVerification = true
	})

	hash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	seed := Models.User{Username: "legacy", PasswordHash: hash}
	if err := e.db.Create(&seed).Error; err != nil {
		t.Fatalf("failed to seed legacy user: %v", err)
	}
	if seed.Language != "en" {
		t.Fatalf("seeded user language = %q, want en", seed.Language)
	}

	status, resp := e.login("legacy", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("legacy user login with required verification status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
}
