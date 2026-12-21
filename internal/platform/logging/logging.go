// Package logging builds the structured slog logger and redacts secrets before they reach any sink.
package logging

import (
	"io"
	"log/slog"
	"strings"
)

// sensitiveKeys are matched case-insensitively as substrings of attribute keys.
var sensitiveKeys = []string{"password", "secret", "token", "authorization", "cookie", "api_key", "apikey", "recovery_code", "otp", "credential"}

// Redacted replaces the value of any sensitive attribute.
const Redacted = "[REDACTED]"

// New returns a JSON (or text) logger writing to w with secret redaction.
func New(w io.Writer, format string, level slog.Level, service string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level, ReplaceAttr: redact}
	var h slog.Handler
	if format == "text" {
		h = slog.NewTextHandler(w, opts)
	} else {
		h = slog.NewJSONHandler(w, opts)
	}
	return slog.New(h).With("service", service)
}

// IsSensitiveKey reports whether a log/attribute key must never carry its real value.
func IsSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	for _, s := range sensitiveKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

func redact(_ []string, a slog.Attr) slog.Attr {
	if a.Value.Kind() != slog.KindGroup && IsSensitiveKey(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	return a
}
