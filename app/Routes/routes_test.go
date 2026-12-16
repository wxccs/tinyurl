package Routes_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/app/Routes"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/auth"
	"github.com/wxccs/tinyurl/internal/config"
	"github.com/wxccs/tinyurl/internal/database"
	"github.com/wxccs/tinyurl/internal/shortid"
)

var testDBSeq atomic.Int64

type testEnv struct {
	t      *testing.T
	server *httptest.Server
	client *http.Client
	db     *gorm.DB
	cfg    *config.Config
}

type apiResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type shortenData struct {
	ShortCode   string     `json:"short_code"`
	ShortUrl    string     `json:"short_url"`
	OriginalUrl string     `json:"original_url"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type managedURL struct {
	ShortCode   string     `json:"short_code"`
	ShortUrl    string     `json:"short_url"`
	OriginalUrl string     `json:"original_url"`
	ExpiresAt   *time.Time `json:"expires_at"`
	Banned      bool       `json:"banned"`
}

type userData struct {
	ID             uint64 `json:"id"`
	Username       string `json:"username"`
	Banned         bool   `json:"banned"`
	KeycloakLinked bool   `json:"keycloak_linked"`
	HasPassword    bool   `json:"has_password"`
}

type pendingData struct {
	Username string `json:"username"`
}

type listData struct {
	Urls []managedURL `json:"urls"`
}

type configData struct {
	Title             string `json:"title"`
	RequireLogin      bool   `json:"require_login"`
	AllowRegistration bool   `json:"allow_registration"`
	KeycloakEnabled   bool   `json:"keycloak_enabled"`
}

func newTestEnv(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	global.Log = logrus.New()
	global.Log.SetOutput(io.Discard)

	cfg := &config.Config{
		ShortURL: config.ShortURLConfig{Length: 7, NodeID: 0},
		Auth: config.AuthConfig{
			RequireLoginForShorten: false,
			AllowRegistration:      true,
			SessionTTLHours:        168,
			Keycloak: config.KeycloakConfig{
				Enabled:  false,
				Scopes:   "openid profile email",
				Issuer:   "",
				ClientID: "",
			},
		},
		Page: config.PageConfig{Title: "Test TinyURL"},
	}
	if mutate != nil {
		mutate(cfg)
	}

	dsn := fmt.Sprintf("file:routes_test_%d?mode=memory&cache=shared", testDBSeq.Add(1))
	db, err := database.Init(&config.DatabaseConfig{Type: "sqlite", Path: dsn})
	if err != nil {
		t.Fatalf("failed to init test database: %v", err)
	}

	global.DB = db
	global.Config = cfg
	global.Generator = shortid.NewGenerator(cfg.ShortURL.NodeID, cfg.ShortURL.Length)
	global.Mailer = nil

	r := gin.New()
	Routes.Setup(r, nil)
	srv := httptest.NewServer(r)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("failed to create cookie jar: %v", err)
	}
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	t.Cleanup(func() {
		srv.Close()
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})

	return &testEnv{t: t, server: srv, client: client, db: db, cfg: cfg}
}

func (e *testEnv) request(method, path string, body any) (*http.Response, []byte) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("failed to marshal request body: %v", err)
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatalf("failed to create request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("failed to read response body: %v", err)
	}
	return resp, raw
}

func (e *testEnv) do(method, path string, body any) (int, apiResp) {
	e.t.Helper()
	resp, raw := e.request(method, path, body)
	var ar apiResp
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &ar); err != nil {
			e.t.Fatalf("failed to decode json response %q: %v", string(raw), err)
		}
	}
	return resp.StatusCode, ar
}

func decodeData[T any](t *testing.T, resp apiResp) T {
	t.Helper()
	var v T
	if len(resp.Data) > 0 && string(resp.Data) != "null" {
		if err := json.Unmarshal(resp.Data, &v); err != nil {
			t.Fatalf("failed to decode response data %q: %v", string(resp.Data), err)
		}
	}
	return v
}

func (e *testEnv) shorten(longURL string, extra map[string]any) (int, apiResp) {
	e.t.Helper()
	body := map[string]any{"url": longURL}
	for k, v := range extra {
		body[k] = v
	}
	return e.do("POST", "/api/shorten", body)
}

func (e *testEnv) register(username, password string) (int, apiResp) {
	e.t.Helper()
	return e.do("POST", "/api/auth/register", map[string]any{
		"username": username,
		"password": password,
	})
}

func (e *testEnv) login(username, password string) (int, apiResp) {
	e.t.Helper()
	return e.do("POST", "/api/auth/login", map[string]any{
		"username": username,
		"password": password,
	})
}

func TestShortenAndRedirectAnonymous(t *testing.T) {
	e := newTestEnv(t, nil)

	status, resp := e.shorten("https://example.com/path", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("shorten status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	data := decodeData[shortenData](t, resp)
	if len(data.ShortCode) != 7 {
		t.Fatalf("short code length = %d, want 7", len(data.ShortCode))
	}
	if data.ExpiresAt != nil {
		t.Fatalf("expected no expiration, got %v", data.ExpiresAt)
	}

	httpResp, _ := e.request("GET", "/"+data.ShortCode, nil)
	if httpResp.StatusCode != http.StatusFound {
		t.Fatalf("redirect status = %d, want 302", httpResp.StatusCode)
	}
	if loc := httpResp.Header.Get("Location"); loc != "https://example.com/path" {
		t.Fatalf("Location = %q", loc)
	}
}

func TestShortenWithExpiration(t *testing.T) {
	e := newTestEnv(t, nil)

	future := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	status, resp := e.shorten("https://example.com/expires-at", map[string]any{
		"expires_at": future.Format(time.RFC3339),
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("shorten status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	data := decodeData[shortenData](t, resp)
	if data.ExpiresAt == nil || !data.ExpiresAt.Equal(future) {
		t.Fatalf("ExpiresAt = %v, want %v", data.ExpiresAt, future)
	}

	before := time.Now().UTC()
	status, resp = e.shorten("https://example.com/expires-in", map[string]any{
		"expires_in": 3600,
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("shorten status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	data = decodeData[shortenData](t, resp)
	if data.ExpiresAt == nil {
		t.Fatal("expected ExpiresAt to be set")
	}
	if data.ExpiresAt.Before(before.Add(3590*time.Second)) || data.ExpiresAt.After(time.Now().UTC().Add(3610*time.Second)) {
		t.Fatalf("ExpiresAt not about one hour from now: %v", data.ExpiresAt)
	}

	status, resp = e.shorten("https://example.com/past", map[string]any{
		"expires_at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
	})
	if status != 400 || resp.Code == 0 {
		t.Fatalf("past expiry status=%d code=%d, want 400 error", status, resp.Code)
	}

	status, resp = e.shorten("https://example.com/negative", map[string]any{
		"expires_in": -1,
	})
	if status != 400 || resp.Code == 0 {
		t.Fatalf("negative expiry status=%d code=%d, want 400 error", status, resp.Code)
	}
}

func TestShortenMaxExpireConfig(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.ShortURL.MaxExpireHours = 1
	})

	status, resp := e.shorten("https://example.com/too-long", map[string]any{"expires_in": 7200})
	if status != 400 || resp.Code == 0 {
		t.Fatalf("too long expiry status=%d code=%d, want 400 error", status, resp.Code)
	}

	status, resp = e.shorten("https://example.com/too-long-at", map[string]any{
		"expires_at": time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339),
	})
	if status != 400 || resp.Code == 0 {
		t.Fatalf("too long expires_at status=%d code=%d, want 400 error", status, resp.Code)
	}

	status, resp = e.shorten("https://example.com/ok", map[string]any{"expires_in": 1800})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("valid expiry status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
}

func TestExpiredLinkDeletedOnAccess(t *testing.T) {
	e := newTestEnv(t, nil)

	past := time.Now().UTC().Add(-time.Minute)
	row := Models.Url{ShortCode: "exp1234", OriginalUrl: "https://example.com/old", ExpiresAt: &past}
	if err := e.db.Create(&row).Error; err != nil {
		t.Fatalf("failed to seed url: %v", err)
	}

	resp, _ := e.request("GET", "/exp1234", nil)
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("expired status = %d, want 410", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "" {
		t.Fatalf("expired link must not redirect, got Location %q", loc)
	}

	var count int64
	if err := e.db.Model(&Models.Url{}).Where("short_code = ?", "exp1234").Count(&count).Error; err != nil {
		t.Fatalf("failed to count urls: %v", err)
	}
	if count != 0 {
		t.Fatalf("expired url row count = %d, want 0", count)
	}
}

func TestBannedLinkBlocked(t *testing.T) {
	e := newTestEnv(t, nil)

	row := Models.Url{ShortCode: "ban1234", OriginalUrl: "https://example.com/banned", Banned: true}
	if err := e.db.Create(&row).Error; err != nil {
		t.Fatalf("failed to seed url: %v", err)
	}

	resp, _ := e.request("GET", "/ban1234", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("banned url status = %d, want 403", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "" {
		t.Fatalf("banned link must not redirect, got Location %q", loc)
	}

	var count int64
	if err := e.db.Model(&Models.Url{}).Where("short_code = ?", "ban1234").Count(&count).Error; err != nil {
		t.Fatalf("failed to count urls: %v", err)
	}
	if count != 1 {
		t.Fatalf("banned url row should remain, count = %d", count)
	}
}

func TestRequireLoginForShorten(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.RequireLoginForShorten = true
	})

	status, resp := e.shorten("https://example.com/anon", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("anonymous shorten status=%d code=%d, want 401/6", status, resp.Code)
	}

	status, resp = e.register("alice", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	user := decodeData[userData](t, resp)

	status, resp = e.shorten("https://example.com/authed", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("authed shorten status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	created := decodeData[shortenData](t, resp)

	var row Models.Url
	if err := e.db.Where("short_code = ?", created.ShortCode).First(&row).Error; err != nil {
		t.Fatalf("failed to query created url: %v", err)
	}
	if row.UserID == nil || *row.UserID != user.ID {
		t.Fatalf("url UserID = %v, want %d", row.UserID, user.ID)
	}

	status, resp = e.do("POST", "/api/auth/logout", nil)
	if status != 200 {
		t.Fatalf("logout status=%d", status)
	}
	status, resp = e.shorten("https://example.com/anon2", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("shorten after logout status=%d code=%d, want 401/6", status, resp.Code)
	}
}

func TestAuthRegisterLoginLogoutMe(t *testing.T) {
	e := newTestEnv(t, nil)

	status, resp := e.do("GET", "/api/auth/me", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("anonymous me status=%d code=%d, want 401/6", status, resp.Code)
	}

	status, resp = e.register("Alice", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	user := decodeData[userData](t, resp)
	if user.Username != "alice" || user.ID == 0 {
		t.Fatalf("unexpected registered user: %+v", user)
	}

	var dbUser Models.User
	if err := e.db.First(&dbUser, user.ID).Error; err != nil {
		t.Fatalf("failed to query user: %v", err)
	}
	if dbUser.PasswordHash == "password123" || !strings.HasPrefix(dbUser.PasswordHash, "$2") {
		t.Fatalf("password was not hashed with bcrypt: %q", dbUser.PasswordHash)
	}

	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("me after register status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	me := decodeData[userData](t, resp)
	if me.ID != user.ID || me.Username != "alice" {
		t.Fatalf("me = %+v, want %+v", me, user)
	}

	status, resp = e.register("alice", "anotherpass1")
	if status != 400 || resp.Code == 0 {
		t.Fatalf("duplicate register status=%d code=%d, want 400 error", status, resp.Code)
	}
	status, resp = e.register("ab", "password123")
	if status != 400 || resp.Code == 0 {
		t.Fatalf("short username status=%d code=%d, want 400 error", status, resp.Code)
	}
	status, resp = e.register("bob", "short")
	if status != 400 || resp.Code == 0 {
		t.Fatalf("short password status=%d code=%d, want 400 error", status, resp.Code)
	}

	status, resp = e.do("POST", "/api/auth/logout", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("logout status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("me after logout status=%d code=%d, want 401/6", status, resp.Code)
	}

	status, resp = e.login("alice", "wrongpass")
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("wrong password status=%d code=%d, want 401/6", status, resp.Code)
	}
	status, resp = e.login("ALICE", "password123")
	if status != 200 || resp.Code != 0 {
		t.Fatalf("login status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("me after login status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
}

func TestRegistrationDisabledByConfig(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.AllowRegistration = false
	})

	status, resp := e.register("alice", "password123")
	if status != http.StatusForbidden || resp.Code != 7 {
		t.Fatalf("disabled register status=%d code=%d, want 403/7", status, resp.Code)
	}
}

func TestBannedUserBlockedAndLinksDisabled(t *testing.T) {
	e := newTestEnv(t, nil)

	status, resp := e.register("alice", "password123")
	if status != 200 {
		t.Fatalf("register status=%d", status)
	}
	user := decodeData[userData](t, resp)

	status, resp = e.shorten("https://example.com/alice-link", nil)
	if status != 200 {
		t.Fatalf("shorten status=%d", status)
	}
	link := decodeData[shortenData](t, resp)

	status, _ = e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me before ban status=%d", status)
	}

	if err := e.db.Model(&Models.User{}).Where("id = ?", user.ID).Update("banned", true).Error; err != nil {
		t.Fatalf("failed to ban user: %v", err)
	}

	status, resp = e.do("GET", "/api/auth/me", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("me while banned status=%d code=%d, want 401/6", status, resp.Code)
	}
	status, resp = e.login("alice", "password123")
	if status != http.StatusForbidden || resp.Code != 7 {
		t.Fatalf("login while banned status=%d code=%d, want 403/7", status, resp.Code)
	}
	httpResp, _ := e.request("GET", "/"+link.ShortCode, nil)
	if httpResp.StatusCode != http.StatusForbidden {
		t.Fatalf("banned owner's link status=%d, want 403", httpResp.StatusCode)
	}

	if err := e.db.Model(&Models.User{}).Where("id = ?", user.ID).Update("banned", false).Error; err != nil {
		t.Fatalf("failed to unban user: %v", err)
	}
	httpResp, _ = e.request("GET", "/"+link.ShortCode, nil)
	if httpResp.StatusCode != http.StatusFound {
		t.Fatalf("unbanned owner's link status=%d, want 302", httpResp.StatusCode)
	}
}

func TestDeduplicationPerOwner(t *testing.T) {
	e := newTestEnv(t, nil)
	target := "https://example.com/same"

	_, respA := e.shorten(target, nil)
	anonFirst := decodeData[shortenData](t, respA)
	_, respA2 := e.shorten(target, nil)
	anonSecond := decodeData[shortenData](t, respA2)
	if anonFirst.ShortCode != anonSecond.ShortCode {
		t.Fatalf("anonymous dedup failed: %q != %q", anonFirst.ShortCode, anonSecond.ShortCode)
	}

	e.register("alice", "password123")
	_, respB := e.shorten(target, nil)
	user1First := decodeData[shortenData](t, respB)
	if user1First.ShortCode == anonFirst.ShortCode {
		t.Fatalf("logged-in user must not reuse anonymous link")
	}
	_, respB2 := e.shorten(target, nil)
	user1Second := decodeData[shortenData](t, respB2)
	if user1First.ShortCode != user1Second.ShortCode {
		t.Fatalf("same-user dedup failed: %q != %q", user1First.ShortCode, user1Second.ShortCode)
	}

	e.register("bob", "password123")
	_, respC := e.shorten(target, nil)
	user2First := decodeData[shortenData](t, respC)
	if user2First.ShortCode == user1First.ShortCode || user2First.ShortCode == anonFirst.ShortCode {
		t.Fatalf("different users must get different links")
	}

	// Requesting an explicit expiry creates a new link instead of reusing the no-expiry one.
	_, respD := e.shorten(target, map[string]any{"expires_in": 3600})
	user2WithExpiry := decodeData[shortenData](t, respD)
	if user2WithExpiry.ShortCode == user2First.ShortCode {
		t.Fatalf("link with explicit expiry should not reuse no-expiry link")
	}
}

func TestUpdateOwnLink(t *testing.T) {
	e := newTestEnv(t, nil)

	e.register("alice", "password123")
	_, resp := e.shorten("https://example.com/update-me", map[string]any{"expires_in": 3600})
	link := decodeData[shortenData](t, resp)

	// Another user cannot update it.
	e.register("bob", "password123")
	status, resp := e.do("PUT", "/api/urls/"+link.ShortCode, map[string]any{
		"original_url": "https://evil.example/",
	})
	if status != http.StatusNotFound {
		t.Fatalf("other user update status=%d code=%d, want 404", status, resp.Code)
	}

	// Anonymous cannot update it.
	e.do("POST", "/api/auth/logout", nil)
	status, resp = e.do("PUT", "/api/urls/"+link.ShortCode, map[string]any{
		"original_url": "https://evil.example/",
	})
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("anonymous update status=%d code=%d, want 401/6", status, resp.Code)
	}

	// Owner can update original URL and expiry.
	e.login("alice", "password123")
	status, resp = e.do("PUT", "/api/urls/"+link.ShortCode, map[string]any{
		"original_url": "https://example.org/new-target",
		"expires_in":   7200,
	})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("owner update status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	updated := decodeData[managedURL](t, resp)
	if updated.OriginalUrl != "https://example.org/new-target" {
		t.Fatalf("updated original_url = %q", updated.OriginalUrl)
	}
	if updated.ExpiresAt == nil || updated.ExpiresAt.Before(time.Now().UTC().Add(7100*time.Second)) {
		t.Fatalf("updated expires_at = %v", updated.ExpiresAt)
	}

	httpResp, _ := e.request("GET", "/"+link.ShortCode, nil)
	if httpResp.StatusCode != http.StatusFound || httpResp.Header.Get("Location") != "https://example.org/new-target" {
		t.Fatalf("redirect after update status=%d location=%q", httpResp.StatusCode, httpResp.Header.Get("Location"))
	}

	// expires_in=0 clears expiration.
	status, resp = e.do("PUT", "/api/urls/"+link.ShortCode, map[string]any{"expires_in": 0})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("clear expiry status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	updated = decodeData[managedURL](t, resp)
	if updated.ExpiresAt != nil {
		t.Fatalf("expires_at after clear = %v, want nil", updated.ExpiresAt)
	}
	var row Models.Url
	if err := e.db.Where("short_code = ?", link.ShortCode).First(&row).Error; err != nil {
		t.Fatalf("failed to query url: %v", err)
	}
	if row.ExpiresAt != nil {
		t.Fatalf("db expires_at after clear = %v, want nil", row.ExpiresAt)
	}

	// Empty expires_at string also clears expiration.
	status, resp = e.do("PUT", "/api/urls/"+link.ShortCode, map[string]any{"expires_at": ""})
	if status != 200 || resp.Code != 0 {
		t.Fatalf("clear expiry with empty string status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}

	// Invalid values are rejected.
	status, resp = e.do("PUT", "/api/urls/"+link.ShortCode, map[string]any{
		"expires_at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
	})
	if status != 400 || resp.Code == 0 {
		t.Fatalf("past expiry update status=%d code=%d, want 400 error", status, resp.Code)
	}
	status, resp = e.do("PUT", "/api/urls/"+link.ShortCode, map[string]any{
		"original_url": "ftp://bad.example",
	})
	if status != 400 || resp.Code == 0 {
		t.Fatalf("invalid url update status=%d code=%d, want 400 error", status, resp.Code)
	}
}

func TestListOwnLinks(t *testing.T) {
	e := newTestEnv(t, nil)

	status, resp := e.do("GET", "/api/urls", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("anonymous list status=%d code=%d, want 401/6", status, resp.Code)
	}

	_, regResp := e.register("alice", "password123")
	alice := decodeData[userData](t, regResp)
	e.shorten("https://example.com/alice-1", nil)
	e.shorten("https://example.com/alice-2", nil)

	// Seed an expired row for alice; it should not be listed.
	past := time.Now().UTC().Add(-time.Hour)
	if err := e.db.Create(&Models.Url{
		ShortCode:   "old1234",
		OriginalUrl: "https://example.com/alice-expired",
		UserID:      &alice.ID,
		ExpiresAt:   &past,
	}).Error; err != nil {
		t.Fatalf("failed to seed expired url: %v", err)
	}

	e.register("bob", "password123")
	e.shorten("https://example.com/bob-1", nil)

	status, resp = e.do("GET", "/api/urls", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("list status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	bobList := decodeData[listData](t, resp)
	if len(bobList.Urls) != 1 || bobList.Urls[0].OriginalUrl != "https://example.com/bob-1" {
		t.Fatalf("unexpected bob list: %+v", bobList.Urls)
	}

	e.do("POST", "/api/auth/logout", nil)
	e.login("alice", "password123")
	status, resp = e.do("GET", "/api/urls", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("alice list status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	aliceList := decodeData[listData](t, resp)
	if len(aliceList.Urls) != 2 {
		t.Fatalf("alice list length = %d, want 2: %+v", len(aliceList.Urls), aliceList.Urls)
	}
	for _, u := range aliceList.Urls {
		if !strings.Contains(u.OriginalUrl, "alice-") {
			t.Fatalf("unexpected url in alice list: %+v", u)
		}
	}
}

func TestOwnShortURLResolution(t *testing.T) {
	e := newTestEnv(t, nil)

	status, resp := e.shorten("https://example.com/original-target", nil)
	if status != 200 {
		t.Fatalf("shorten status=%d", status)
	}
	created := decodeData[shortenData](t, resp)

	serverURL, err := url.Parse(e.server.URL)
	if err != nil {
		t.Fatalf("failed to parse server url: %v", err)
	}
	selfShort := "http://" + serverURL.Host + "/" + created.ShortCode

	status, resp = e.shorten(selfShort, nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("resolve own short url status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	resolved := decodeData[shortenData](t, resp)
	if resolved.OriginalUrl != "https://example.com/original-target" {
		t.Fatalf("resolved original_url = %q", resolved.OriginalUrl)
	}
	if resolved.ShortCode != created.ShortCode {
		t.Fatalf("resolved short_code = %q, want %q", resolved.ShortCode, created.ShortCode)
	}
}

func TestPublicConfigExposesAuthSettings(t *testing.T) {
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Page.Title = "Custom Title"
		cfg.Auth.RequireLoginForShorten = true
		cfg.Auth.AllowRegistration = false
		cfg.Auth.Keycloak.Enabled = true
	})

	status, resp := e.do("GET", "/api/config", nil)
	if status != 200 || resp.Code != 0 {
		t.Fatalf("config status=%d code=%d msg=%s", status, resp.Code, resp.Msg)
	}
	data := decodeData[configData](t, resp)
	if data.Title != "Custom Title" || !data.RequireLogin || data.AllowRegistration || !data.KeycloakEnabled {
		t.Fatalf("unexpected public config: %+v", data)
	}
}

func keycloakConfig(kc *httptest.Server) config.KeycloakConfig {
	return config.KeycloakConfig{
		Enabled:      true,
		Issuer:       kc.URL,
		ClientID:     "tinyurl",
		ClientSecret: "kc-secret",
		Scopes:       "openid profile email",
	}
}

func newFakeKeycloak(t *testing.T) *httptest.Server {
	return newFakeKeycloakUser(t, "kc-sub-1", "kcuser")
}

func newFakeKeycloakUser(t *testing.T, subject string, username string) *httptest.Server {
	t.Helper()

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		base := srv.URL
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 base,
			"authorization_endpoint": base + "/auth",
			"token_endpoint":         base + "/token",
			"userinfo_endpoint":      base + "/userinfo",
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("grant_type") != "authorization_code" ||
			r.FormValue("code") != "good-code" ||
			r.FormValue("client_id") != "tinyurl" ||
			r.FormValue("client_secret") != "kc-secret" ||
			r.FormValue("redirect_uri") == "" {
			http.Error(w, "invalid token request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fake-access-token",
			"token_type":   "Bearer",
			"expires_in":   300,
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-access-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub":                subject,
			"preferred_username": username,
			"email":              username + "@example.com",
			"name":               "Keycloak User",
		})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func (e *testEnv) startKeycloakLogin() (state string, redirectURI string, location string) {
	e.t.Helper()
	return e.startKeycloakFlow("/api/auth/keycloak/login")
}

func (e *testEnv) startKeycloakLink() (state string, redirectURI string, location string) {
	e.t.Helper()
	return e.startKeycloakFlow("/api/auth/keycloak/link")
}

func (e *testEnv) startKeycloakFlow(path string) (state string, redirectURI string, location string) {
	e.t.Helper()
	resp, _ := e.request("GET", path, nil)
	if resp.StatusCode != http.StatusFound {
		e.t.Fatalf("%s status = %d, want 302", path, resp.StatusCode)
	}
	location = resp.Header.Get("Location")
	parsed, err := url.Parse(location)
	if err != nil {
		e.t.Fatalf("failed to parse keycloak location: %v", err)
	}
	q := parsed.Query()
	return q.Get("state"), q.Get("redirect_uri"), location
}

func TestKeycloakLoginFlow(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = config.KeycloakConfig{
			Enabled:      true,
			Issuer:       kc.URL,
			ClientID:     "tinyurl",
			ClientSecret: "kc-secret",
			Scopes:       "openid profile email",
		}
	})

	state, redirectURI, location := e.startKeycloakLogin()
	if state == "" {
		t.Fatal("missing state in keycloak login redirect")
	}
	if redirectURI != e.server.URL+"/api/auth/keycloak/callback" {
		t.Fatalf("redirect_uri = %q", redirectURI)
	}
	parsed, _ := url.Parse(location)
	q := parsed.Query()
	if q.Get("response_type") != "code" || q.Get("client_id") != "tinyurl" {
		t.Fatalf("unexpected authorization query: %v", q)
	}
	if !strings.Contains(q.Get("scope"), "openid") {
		t.Fatalf("unexpected scope: %q", q.Get("scope"))
	}

	callbackPath := "/api/auth/keycloak/callback?code=good-code&state=" + url.QueryEscape(state)
	resp, _ := e.request("GET", callbackPath, nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Fatalf("keycloak callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}

	status, apiResp := e.do("GET", "/api/auth/me", nil)
	if status != 200 || apiResp.Code != 0 {
		t.Fatalf("me after keycloak login status=%d code=%d msg=%s", status, apiResp.Code, apiResp.Msg)
	}
	me := decodeData[userData](t, apiResp)
	if me.Username != "kcuser" {
		t.Fatalf("keycloak username = %q, want kcuser", me.Username)
	}

	var user Models.User
	if err := e.db.First(&user, me.ID).Error; err != nil {
		t.Fatalf("failed to query keycloak user: %v", err)
	}
	if user.KeycloakSubject == nil || *user.KeycloakSubject != "kc-sub-1" {
		t.Fatalf("keycloak subject = %v, want kc-sub-1", user.KeycloakSubject)
	}
	if user.PasswordHash != "" {
		t.Fatalf("keycloak user should not have a local password hash")
	}

	// Logging in again with the same Keycloak subject reuses the local user.
	e.do("POST", "/api/auth/logout", nil)
	state, _, _ = e.startKeycloakLogin()
	resp, _ = e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("second keycloak callback status=%d", resp.StatusCode)
	}
	var count int64
	if err := e.db.Model(&Models.User{}).Where("keycloak_subject = ?", "kc-sub-1").Count(&count).Error; err != nil {
		t.Fatalf("failed to count keycloak users: %v", err)
	}
	if count != 1 {
		t.Fatalf("keycloak user count = %d, want 1", count)
	}
}

func TestKeycloakUsernameConflictRequiresConfirmation(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	passwordHash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	local := Models.User{Username: "kcuser", PasswordHash: passwordHash}
	if err := e.db.Create(&local).Error; err != nil {
		t.Fatalf("failed to seed local user: %v", err)
	}

	state, _, _ := e.startKeycloakLogin()
	resp, _ := e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/?keycloak_bind=1" {
		t.Fatalf("keycloak callback status=%d location=%q, want 302 to /?keycloak_bind=1", resp.StatusCode, resp.Header.Get("Location"))
	}

	status, _ := e.do("GET", "/api/auth/me", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("me after unconfirmed keycloak login status=%d, want 401", status)
	}

	var localReloaded Models.User
	if err := e.db.First(&localReloaded, local.ID).Error; err != nil {
		t.Fatalf("failed to reload local user: %v", err)
	}
	if localReloaded.KeycloakSubject != nil {
		t.Fatalf("local user must not be linked before confirmation: %v", *localReloaded.KeycloakSubject)
	}

	var count int64
	if err := e.db.Model(&Models.User{}).Count(&count).Error; err != nil {
		t.Fatalf("failed to count users: %v", err)
	}
	if count != 1 {
		t.Fatalf("unconfirmed login must not create a new user, count=%d", count)
	}
}

func TestKeycloakLoginConfirmBindFlow(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	passwordHash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	local := Models.User{Username: "kcuser", PasswordHash: passwordHash}
	if err := e.db.Create(&local).Error; err != nil {
		t.Fatalf("failed to seed local user: %v", err)
	}

	state, _, _ := e.startKeycloakLogin()
	resp, _ := e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/?keycloak_bind=1" {
		t.Fatalf("keycloak callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}

	status, apiResp := e.do("GET", "/api/auth/keycloak/pending", nil)
	if status != 200 || apiResp.Code != 0 {
		t.Fatalf("pending status=%d code=%d msg=%s", status, apiResp.Code, apiResp.Msg)
	}
	pending := decodeData[pendingData](t, apiResp)
	if pending.Username != "kcuser" {
		t.Fatalf("pending username = %q, want kcuser", pending.Username)
	}

	status, apiResp = e.do("POST", "/api/auth/keycloak/bind", map[string]any{"password": "wrongpass"})
	if status != http.StatusUnauthorized || apiResp.Code != 6 {
		t.Fatalf("wrong password bind status=%d code=%d, want 401/6", status, apiResp.Code)
	}

	status, apiResp = e.do("POST", "/api/auth/keycloak/bind", map[string]any{"password": "password123"})
	if status != 200 || apiResp.Code != 0 {
		t.Fatalf("bind status=%d code=%d msg=%s", status, apiResp.Code, apiResp.Msg)
	}
	bound := decodeData[userData](t, apiResp)
	if bound.ID != local.ID || bound.Username != "kcuser" || !bound.KeycloakLinked || !bound.HasPassword {
		t.Fatalf("unexpected bound user: %+v", bound)
	}

	status, apiResp = e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me after bind status=%d", status)
	}
	me := decodeData[userData](t, apiResp)
	if me.ID != local.ID || !me.KeycloakLinked {
		t.Fatalf("me after bind = %+v, want local user %d linked", me, local.ID)
	}

	var reloaded Models.User
	if err := e.db.First(&reloaded, local.ID).Error; err != nil {
		t.Fatalf("failed to reload local user: %v", err)
	}
	if reloaded.KeycloakSubject == nil || *reloaded.KeycloakSubject != "kc-sub-1" {
		t.Fatalf("keycloak subject = %v, want kc-sub-1", reloaded.KeycloakSubject)
	}

	// Pending token is single-use.
	status, apiResp = e.do("POST", "/api/auth/keycloak/bind", map[string]any{"password": "password123"})
	if status != http.StatusBadRequest || apiResp.Code == 0 {
		t.Fatalf("reused pending bind status=%d code=%d, want 400 error", status, apiResp.Code)
	}

	// Local password login still works, and Keycloak login maps to the same account.
	e.do("POST", "/api/auth/logout", nil)
	status, _ = e.login("kcuser", "password123")
	if status != 200 {
		t.Fatalf("local login after bind status=%d", status)
	}
	e.do("POST", "/api/auth/logout", nil)
	state, _, _ = e.startKeycloakLogin()
	resp, _ = e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Fatalf("keycloak login after bind status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	_, apiResp = e.do("GET", "/api/auth/me", nil)
	me = decodeData[userData](t, apiResp)
	if me.ID != local.ID {
		t.Fatalf("keycloak login after bind user id = %d, want %d", me.ID, local.ID)
	}
}

func TestKeycloakLinkFlow(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	_, regResp := e.register("alice", "password123")
	alice := decodeData[userData](t, regResp)
	_, shortenResp := e.shorten("https://example.com/alice-owned", nil)
	link := decodeData[shortenData](t, shortenResp)

	state, _, _ := e.startKeycloakLink()
	if state == "" {
		t.Fatal("missing state in keycloak link redirect")
	}
	resp, _ := e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Fatalf("link callback status=%d location=%q, want 302 to /", resp.StatusCode, resp.Header.Get("Location"))
	}

	status, apiResp := e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me after link status=%d", status)
	}
	me := decodeData[userData](t, apiResp)
	if me.ID != alice.ID || !me.KeycloakLinked || !me.HasPassword {
		t.Fatalf("me after link = %+v", me)
	}

	var user Models.User
	if err := e.db.First(&user, alice.ID).Error; err != nil {
		t.Fatalf("failed to query linked user: %v", err)
	}
	if user.KeycloakSubject == nil || *user.KeycloakSubject != "kc-sub-1" {
		t.Fatalf("keycloak subject = %v, want kc-sub-1", user.KeycloakSubject)
	}

	// Logging in through Keycloak afterwards maps to the same local account.
	e.do("POST", "/api/auth/logout", nil)
	state, _, _ = e.startKeycloakLogin()
	resp, _ = e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Fatalf("keycloak login after link status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	status, apiResp = e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me after keycloak login status=%d", status)
	}
	me = decodeData[userData](t, apiResp)
	if me.ID != alice.ID || me.Username != "alice" {
		t.Fatalf("keycloak login user = %+v, want alice %d", me, alice.ID)
	}

	status, apiResp = e.do("GET", "/api/urls", nil)
	if status != 200 {
		t.Fatalf("alice urls status=%d", status)
	}
	urls := decodeData[listData](t, apiResp)
	if len(urls.Urls) != 1 || urls.Urls[0].ShortCode != link.ShortCode {
		t.Fatalf("linked account lost short urls: %+v", urls.Urls)
	}
}

func TestKeycloakLinkRequiresLogin(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	status, resp := e.do("GET", "/api/auth/keycloak/link", nil)
	if status != http.StatusUnauthorized || resp.Code != 6 {
		t.Fatalf("anonymous link status=%d code=%d, want 401/6", status, resp.Code)
	}
}

func TestKeycloakLinkConflicts(t *testing.T) {
	t.Run("keycloak account already linked to another user", func(t *testing.T) {
		kc := newFakeKeycloak(t)
		e := newTestEnv(t, func(cfg *config.Config) {
			cfg.Auth.Keycloak = keycloakConfig(kc)
		})

		e.register("alice", "password123")
		state, _, _ := e.startKeycloakLink()
		resp, _ := e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("alice link status=%d", resp.StatusCode)
		}
		e.do("POST", "/api/auth/logout", nil)

		_, regResp := e.register("bob", "password123")
		bob := decodeData[userData](t, regResp)
		state, _, _ = e.startKeycloakLink()
		status, apiResp := e.do("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
		if status != http.StatusConflict || apiResp.Code == 0 {
			t.Fatalf("conflicting link status=%d code=%d, want 409 error", status, apiResp.Code)
		}

		var reloaded Models.User
		if err := e.db.First(&reloaded, bob.ID).Error; err != nil {
			t.Fatalf("failed to reload bob: %v", err)
		}
		if reloaded.KeycloakSubject != nil {
			t.Fatalf("bob must not be linked on conflict: %v", *reloaded.KeycloakSubject)
		}
	})

	t.Run("local account already linked to another keycloak account", func(t *testing.T) {
		kc := newFakeKeycloakUser(t, "kc-sub-2", "other")
		e := newTestEnv(t, func(cfg *config.Config) {
			cfg.Auth.Keycloak = keycloakConfig(kc)
		})

		_, regResp := e.register("alice", "password123")
		alice := decodeData[userData](t, regResp)
		existing := "kc-sub-1"
		if err := e.db.Model(&Models.User{}).Where("id = ?", alice.ID).Update("keycloak_subject", existing).Error; err != nil {
			t.Fatalf("failed to seed keycloak subject: %v", err)
		}

		state, _, _ := e.startKeycloakLink()
		status, apiResp := e.do("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
		if status != http.StatusConflict || apiResp.Code == 0 {
			t.Fatalf("already-linked link status=%d code=%d, want 409 error", status, apiResp.Code)
		}

		var reloaded Models.User
		if err := e.db.First(&reloaded, alice.ID).Error; err != nil {
			t.Fatalf("failed to reload alice: %v", err)
		}
		if reloaded.KeycloakSubject == nil || *reloaded.KeycloakSubject != existing {
			t.Fatalf("alice subject changed to %v", reloaded.KeycloakSubject)
		}
	})
}

func TestKeycloakUnlink(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	_, regResp := e.register("alice", "password123")
	alice := decodeData[userData](t, regResp)
	state, _, _ := e.startKeycloakLink()
	resp, _ := e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("link status=%d", resp.StatusCode)
	}

	status, apiResp := e.do("POST", "/api/auth/keycloak/unlink", nil)
	if status != 200 || apiResp.Code != 0 {
		t.Fatalf("unlink status=%d code=%d msg=%s", status, apiResp.Code, apiResp.Msg)
	}
	me := decodeData[userData](t, apiResp)
	if me.ID != alice.ID || me.KeycloakLinked {
		t.Fatalf("unlink response = %+v, want unlinked alice", me)
	}

	var reloaded Models.User
	if err := e.db.First(&reloaded, alice.ID).Error; err != nil {
		t.Fatalf("failed to reload alice: %v", err)
	}
	if reloaded.KeycloakSubject != nil {
		t.Fatalf("subject after unlink = %v, want nil", reloaded.KeycloakSubject)
	}

	e.do("POST", "/api/auth/logout", nil)
	status, apiResp = e.do("POST", "/api/auth/keycloak/unlink", nil)
	if status != http.StatusUnauthorized || apiResp.Code != 6 {
		t.Fatalf("anonymous unlink status=%d code=%d, want 401/6", status, apiResp.Code)
	}
}

func TestKeycloakOnlyAccountCannotUnlink(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	state, _, _ := e.startKeycloakLogin()
	resp, _ := e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("keycloak login status=%d", resp.StatusCode)
	}

	status, apiResp := e.do("POST", "/api/auth/keycloak/unlink", nil)
	if status != http.StatusBadRequest || apiResp.Code == 0 {
		t.Fatalf("keycloak-only unlink status=%d code=%d, want 400 error", status, apiResp.Code)
	}

	_, meResp := e.do("GET", "/api/auth/me", nil)
	me := decodeData[userData](t, meResp)
	if !me.KeycloakLinked || me.HasPassword {
		t.Fatalf("keycloak-only user flags = %+v", me)
	}
}

func TestKeycloakStateMismatchRejected(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = config.KeycloakConfig{
			Enabled:      true,
			Issuer:       kc.URL,
			ClientID:     "tinyurl",
			ClientSecret: "kc-secret",
			Scopes:       "openid profile email",
		}
	})

	e.startKeycloakLogin()
	status, resp := e.do("GET", "/api/auth/keycloak/callback?code=good-code&state=wrong-state", nil)
	if status != 400 || resp.Code == 0 {
		t.Fatalf("state mismatch status=%d code=%d, want 400 error", status, resp.Code)
	}
	status, _ = e.do("GET", "/api/auth/me", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("me after state mismatch status=%d, want 401", status)
	}
}

func TestKeycloakLinkStateBoundToUser(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	_, aliceResp := e.register("alice", "password123")
	alice := decodeData[userData](t, aliceResp)
	state, _, _ := e.startKeycloakLink()
	e.do("POST", "/api/auth/logout", nil)

	_, bobResp := e.register("bob", "password123")
	bob := decodeData[userData](t, bobResp)
	status, apiResp := e.do("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if status != http.StatusBadRequest || apiResp.Code == 0 {
		t.Fatalf("cross-user link state status=%d code=%d, want 400 error", status, apiResp.Code)
	}

	for _, id := range []uint64{alice.ID, bob.ID} {
		var user Models.User
		if err := e.db.First(&user, id).Error; err != nil {
			t.Fatalf("failed to reload user %d: %v", id, err)
		}
		if user.KeycloakSubject != nil {
			t.Fatalf("user %d must not be linked, got subject %q", id, *user.KeycloakSubject)
		}
	}
}

func TestKeycloakStateSingleUse(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	state, _, _ := e.startKeycloakLogin()
	callbackPath := "/api/auth/keycloak/callback?code=good-code&state=" + url.QueryEscape(state)
	resp, _ := e.request("GET", callbackPath, nil)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("first callback status=%d, want 302", resp.StatusCode)
	}
	status, apiResp := e.do("GET", callbackPath, nil)
	if status != http.StatusBadRequest || apiResp.Code == 0 {
		t.Fatalf("replayed state status=%d code=%d, want 400 error", status, apiResp.Code)
	}
	status, _ = e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me after replayed state status=%d, want 200", status)
	}
}

func TestKeycloakCallbackRequiresStateCookie(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = keycloakConfig(kc)
	})

	state, _, _ := e.startKeycloakLogin()
	callbackPath := "/api/auth/keycloak/callback?code=good-code&state=" + url.QueryEscape(state)

	freshClient := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := freshClient.Get(e.server.URL + callbackPath)
	if err != nil {
		t.Fatalf("fresh callback request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("callback without state cookie status=%d, want 400", resp.StatusCode)
	}

	// The valid browser can still complete its own flow because the state was not consumed.
	resp2, _ := e.request("GET", callbackPath, nil)
	if resp2.StatusCode != http.StatusFound {
		t.Fatalf("original callback status=%d, want 302", resp2.StatusCode)
	}
	status, _ := e.do("GET", "/api/auth/me", nil)
	if status != 200 {
		t.Fatalf("me after original callback status=%d, want 200", status)
	}
}

func TestLoginRotatesSession(t *testing.T) {
	e := newTestEnv(t, nil)

	status, _ := e.register("alice", "password123")
	if status != 200 {
		t.Fatalf("register status=%d", status)
	}
	serverURL, err := url.Parse(e.server.URL)
	if err != nil {
		t.Fatalf("failed to parse server url: %v", err)
	}
	var oldToken string
	for _, ck := range e.client.Jar.Cookies(serverURL) {
		if ck.Name == auth.CookieName {
			oldToken = ck.Value
		}
	}
	if oldToken == "" {
		t.Fatal("missing session cookie after register")
	}

	status, _ = e.login("alice", "password123")
	if status != 200 {
		t.Fatalf("login status=%d", status)
	}

	req, err := http.NewRequest("GET", e.server.URL+"/api/auth/me", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: oldToken})
	oldClient := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := oldClient.Do(req)
	if err != nil {
		t.Fatalf("old session request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session status=%d, want 401", resp.StatusCode)
	}
}

func TestKeycloakBannedUserRejected(t *testing.T) {
	kc := newFakeKeycloak(t)
	e := newTestEnv(t, func(cfg *config.Config) {
		cfg.Auth.Keycloak = config.KeycloakConfig{
			Enabled:      true,
			Issuer:       kc.URL,
			ClientID:     "tinyurl",
			ClientSecret: "kc-secret",
			Scopes:       "openid profile email",
		}
	})

	state, _, _ := e.startKeycloakLogin()
	resp, _ := e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("initial keycloak login status=%d", resp.StatusCode)
	}
	_, apiResp := e.do("GET", "/api/auth/me", nil)
	me := decodeData[userData](t, apiResp)

	if err := e.db.Model(&Models.User{}).Where("id = ?", me.ID).Update("banned", true).Error; err != nil {
		t.Fatalf("failed to ban keycloak user: %v", err)
	}
	e.do("POST", "/api/auth/logout", nil)

	state, _, _ = e.startKeycloakLogin()
	resp, _ = e.request("GET", "/api/auth/keycloak/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("banned keycloak login status=%d, want 403", resp.StatusCode)
	}
	status, _ := e.do("GET", "/api/auth/me", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("me after banned keycloak login status=%d, want 401", status)
	}
}

func TestKeycloakDisabled(t *testing.T) {
	e := newTestEnv(t, nil)
	status, resp := e.do("GET", "/api/auth/keycloak/login", nil)
	if status != http.StatusNotFound || resp.Code == 0 {
		t.Fatalf("disabled keycloak status=%d code=%d, want 404 error", status, resp.Code)
	}
}
