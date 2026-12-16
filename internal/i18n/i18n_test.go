package i18n

import "testing"

func TestNormalizeLanguage(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"en", "en"},
		{"zh", "zh"},
		{"zh-Hant", "zh-Hant"},
		{"zh-hant", "zh-Hant"},
		{"zh-TW", "zh-Hant"},
		{"zh-HK", "zh-Hant"},
		{"zh-CN", "zh"},
		{"en-US", "en"},
		{"AR", "ar"},
		{"unknown", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeLanguage(tc.in); got != tc.want {
			t.Errorf("NormalizeLanguage(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveLanguage(t *testing.T) {
	if got := ResolveLanguage("fr"); got != "fr" {
		t.Fatalf("ResolveLanguage(fr) = %q", got)
	}
	if got := ResolveLanguage("xx"); got != "en" {
		t.Fatalf("ResolveLanguage(xx) = %q, want en", got)
	}
}

func TestParseAcceptLanguage(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"zh-CN,zh;q=0.9,en;q=0.8", "zh"},
		{"fr-FR,fr;q=0.9,en-US;q=0.8", "fr"},
		{"ja-JP,ja;q=0.9", "ja"},
		{"xx-YY,de;q=0.5", "de"},
		{"", "en"},
		{"*", "en"},
	}
	for _, tc := range cases {
		if got := ParseAcceptLanguage(tc.header); got != tc.want {
			t.Errorf("ParseAcceptLanguage(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

func TestEmailTranslationsCoverAllSupportedLanguages(t *testing.T) {
	for _, code := range SupportedLanguages() {
		subject, body := VerificationEmail(code, "alice", "https://example.com/?verify_email=token", 24)
		if subject == "" || body == "" {
			t.Fatalf("missing verification template for %s", code)
		}
		subject, body = PasswordResetEmail(code, "alice", "https://example.com/?reset_password=token", 60)
		if subject == "" || body == "" {
			t.Fatalf("missing reset template for %s", code)
		}
	}
}

func TestEmailTranslationUsesRequestedLanguage(t *testing.T) {
	subject, body := VerificationEmail("zh", "alice", "https://example.com/verify", 24)
	if subject != "验证你的 TinyURL 邮箱地址" {
		t.Fatalf("unexpected zh subject: %q", subject)
	}
	if !contains(body, "alice") || !contains(body, "https://example.com/verify") || !contains(body, "24") {
		t.Fatalf("zh body missing data: %q", body)
	}
	fallbackSubject, _ := VerificationEmail("unknown", "alice", "https://example.com/verify", 24)
	if fallbackSubject != "Verify your TinyURL email address" {
		t.Fatalf("unexpected fallback subject: %q", fallbackSubject)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
