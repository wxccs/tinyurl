package mailer

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestIsConfigured(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"empty", Config{}, false},
		{"host without from", Config{Host: "smtp.example.com"}, false},
		{"from without host", Config{From: "tinyurl@example.com"}, false},
		{"host and from", Config{Host: "smtp.example.com", From: "tinyurl@example.com"}, true},
		{"host and display from", Config{Host: " smtp.example.com ", From: " TinyURL <no-reply@example.com> "}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsConfigured(tc.cfg); got != tc.want {
				t.Fatalf("IsConfigured = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildMessageSanitizesHeaders(t *testing.T) {
	raw := buildMessage("TinyURL <no-reply@example.com>", Message{
		To:      "alice@example.com",
		Subject: "Hello\r\nBcc: evil@example.com",
		Body:    "line one\nline two",
	})
	text := string(raw)
	if contains(text, "\r\nBcc:") || contains(text, "\nBcc:") {
		t.Fatalf("header injection was not sanitized: %q", text)
	}
	if !contains(text, "Subject: HelloBcc: evil@example.com\r\n") {
		t.Fatalf("unexpected subject line: %q", text)
	}
	if !contains(text, "line one\r\nline two") {
		t.Fatalf("body line endings not normalized: %q", text)
	}
}

func TestExtractAddress(t *testing.T) {
	if got := extractAddress("TinyURL <no-reply@example.com>"); got != "no-reply@example.com" {
		t.Fatalf("extractAddress(display) = %q", got)
	}
	if got := extractAddress("plain@example.com"); got != "plain@example.com" {
		t.Fatalf("extractAddress(plain) = %q", got)
	}
}

func TestSendNotConfigured(t *testing.T) {
	s := NewSMTP(Config{})
	err := s.Send(context.Background(), Message{To: "alice@example.com", Subject: "hi", Body: "body"})
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Send error = %v, want ErrNotConfigured", err)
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

func TestSMTPSend(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	var received bytes.Buffer
	done := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			close(done)
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		writeLine := func(line string) {
			_, _ = writer.WriteString(line + "\r\n")
			_ = writer.Flush()
		}
		writeLine("220 localhost ESMTP")
		inData := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					writeLine("250 OK")
					continue
				}
				received.WriteString(line + "\n")
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
				writeLine("250 localhost")
			case strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
				writeLine("250 OK")
			case line == "DATA":
				inData = true
				writeLine("354 End data with <CR><LF>.<CR><LF>")
			case line == "QUIT":
				writeLine("221 Bye")
				close(done)
				return
			default:
				writeLine("250 OK")
			}
		}
	}()

	addr := ln.Addr().(*net.TCPAddr)
	sender := NewSMTP(Config{
		Host: "127.0.0.1",
		Port: addr.Port,
		From: "TinyURL <no-reply@example.com>",
	})
	if err := sender.Send(context.Background(), Message{
		To:      "alice@example.com",
		Subject: "Verify email",
		Body:    "Hello\nWorld",
	}); err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("fake smtp server did not finish")
	}
	text := received.String()
	for _, want := range []string{
		"From: TinyURL <no-reply@example.com>",
		"To: alice@example.com",
		"Subject: Verify email",
		"Hello",
		"World",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("message missing %q:\n%s", want, text)
		}
	}
}
