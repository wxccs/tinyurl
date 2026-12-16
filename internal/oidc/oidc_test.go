package oidc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDiscoverRejectsIssuerMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 "https://evil.example/realms/tinyurl",
			"authorization_endpoint": "https://evil.example/auth",
			"token_endpoint":         "https://evil.example/token",
			"userinfo_endpoint":      "https://evil.example/userinfo",
		})
	}))
	t.Cleanup(srv.Close)

	client := NewClient(time.Second)
	if _, err := client.Discover(context.Background(), srv.URL); err == nil {
		t.Fatal("Discover should reject mismatched issuer")
	}
}

func TestDiscoverAcceptsConfiguredIssuer(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 srv.URL,
			"authorization_endpoint": srv.URL + "/auth",
			"token_endpoint":         srv.URL + "/token",
			"userinfo_endpoint":      srv.URL + "/userinfo",
		})
	}))
	t.Cleanup(srv.Close)

	client := NewClient(time.Second)
	provider, err := client.Discover(context.Background(), srv.URL+"/")
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}
	if provider.AuthorizationEndpoint != srv.URL+"/auth" {
		t.Fatalf("authorization endpoint = %q", provider.AuthorizationEndpoint)
	}
}
