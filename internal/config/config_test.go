package config

import (
	"strings"
	"testing"
	"time"
)

const testKey = "v1:MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE=" // 32 ASCII bytes

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x", "ENCRYPTION_KEYS": testKey}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Env != EnvDevelopment || c.HTTPAddr != ":8080" || c.SessionTTL != 30*24*time.Hour || c.EncryptionActiveKey != "v1" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.Origin() != "http://localhost:3000" {
		t.Fatalf("origin = %s", c.Origin())
	}
}

func TestLoadRejectsInsecureProduction(t *testing.T) {
	_, err := Load(env(map[string]string{
		"APP_ENV": "production", "DATABASE_URL": "postgres://x", "ENCRYPTION_KEYS": testKey,
		"COOKIE_SECURE": "false", "APP_URL": "http://social.example.com", "MAIL_DRIVER": "memory",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"COOKIE_SECURE", "https", "MAIL_DRIVER"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestLoadRejectsBadKeyring(t *testing.T) {
	cases := map[string]map[string]string{
		"short key":      {"ENCRYPTION_KEYS": "v1:c2hvcnQ="},
		"missing active": {"ENCRYPTION_KEYS": testKey, "ENCRYPTION_ACTIVE_KEY": "v9"},
		"no keys":        {},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			m["DATABASE_URL"] = "postgres://x"
			if _, err := Load(env(m)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestPublishingSafetyDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "x", "ENCRYPTION_KEYS": testKey}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Publishing.AllowRealPublishing {
		t.Fatal("real publishing must be off unless explicitly enabled")
	}
	if !c.Publishing.AllowMockProvider || c.Media.Driver != "local" || c.Media.Bucket != "dream-social-media" {
		t.Fatalf("dev defaults: %+v %+v", c.Publishing, c.Media)
	}
	_, err = Load(env(map[string]string{"APP_ENV": "production", "DATABASE_URL": "x", "ENCRYPTION_KEYS": testKey, "APP_URL": "https://s.example.com",
		"ALLOW_MOCK_PROVIDER": "true", "MEDIA_DRIVER": "local"}))
	if err == nil || !strings.Contains(err.Error(), "ALLOW_MOCK_PROVIDER") || !strings.Contains(err.Error(), "MEDIA_DRIVER") {
		t.Fatalf("production must refuse the mock provider and local media: %v", err)
	}
	c, _ = Load(env(map[string]string{"APP_ENV": "production", "DATABASE_URL": "x", "ENCRYPTION_KEYS": testKey, "APP_URL": "https://s.example.com", "MEDIA_DRIVER": "s3"}))
	if c == nil || c.Publishing.AllowMockProvider {
		t.Fatal("mock provider must default to off in production")
	}
}

func TestTrustedProxies(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "x", "ENCRYPTION_KEYS": testKey, "TRUSTED_PROXIES": "10.0.0.0/8, 127.0.0.1"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[1].String() != "127.0.0.1/32" {
		t.Fatalf("got %v", c.TrustedProxies)
	}
}

func TestAnalyticsDefaultsAndRetentionFloor(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "x", "ENCRYPTION_KEYS": testKey}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Analytics != (AnalyticsConfig{RetentionDays: 730}) {
		t.Fatalf("collection must be off by default: %+v", c.Analytics)
	}
	_, err = Load(env(map[string]string{"DATABASE_URL": "x", "ENCRYPTION_KEYS": testKey, "ANALYTICS_RETENTION_DAYS": "29"}))
	if err == nil || !strings.Contains(err.Error(), "ANALYTICS_RETENTION_DAYS") {
		t.Fatalf("a short retention must be refused at startup: %v", err)
	}
}
