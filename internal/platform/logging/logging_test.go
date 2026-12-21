package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactsSensitiveAttributes(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "json", slog.LevelDebug, "test")
	log.Info("login", "email", "a@b.co", "password", "hunter2hunter2", "access_token", "EAAB123", slog.Group("req", "Authorization", "Bearer x"))
	out := buf.String()
	for _, leaked := range []string{"hunter2hunter2", "EAAB123", "Bearer x"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("secret %q leaked into log: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "a@b.co") || !strings.Contains(out, Redacted) {
		t.Fatalf("unexpected log output: %s", out)
	}
}
