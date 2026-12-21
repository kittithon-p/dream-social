package mail

import (
	"strings"
	"testing"
	"time"
)

func TestRenderEncodesThaiSubject(t *testing.T) {
	subject, body := PasswordReset("th", "สมชาย", "https://social.example.com/reset-password?token=abc", time.Hour)
	raw := string(Render("Dream Social <no-reply@example.com>", "a@example.com", subject, body, time.Unix(0, 0)))
	if !strings.Contains(raw, "Subject: =?utf-8?b?") {
		t.Fatalf("subject not RFC 2047 encoded: %s", raw)
	}
	if !strings.Contains(raw, "60 นาที") || !strings.Contains(raw, "\r\n") {
		t.Fatalf("unexpected body: %s", raw)
	}
}
