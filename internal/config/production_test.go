package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProductionRefusesPlaceholderSecrets(t *testing.T) {
	values := map[string]string{
		"APP_ENV": "production", "APP_URL": "https://s.example.com", "MEDIA_DRIVER": "s3", "ENCRYPTION_KEYS": testKey,
		"DATABASE_URL":      "postgres://dream_social:change-me-strong-random@postgres:5432/dream_social",
		"REDIS_URL":         "redis://:change-me-strong-random@redis:6379/0",
		"POSTGRES_PASSWORD": "change-me-strong-random",
	}
	_, err := Load(env(values))
	if err == nil {
		t.Fatal("production started with example passwords")
	}
	for _, key := range []string{"DATABASE_URL", "REDIS_URL", "POSTGRES_PASSWORD"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not name %s: %v", key, err)
		}
	}
	if strings.Contains(err.Error(), "change-me-strong") {
		t.Errorf("error prints the value: %v", err)
	}
	// Development keeps working with the example file.
	values["APP_ENV"] = "development"
	if _, err := Load(env(values)); err != nil {
		t.Fatalf("development: %v", err)
	}
}

// docker compose must run production whatever .env says; .env.example itself is for development.
func TestComposeForcesProductionSettings(t *testing.T) {
	compose := readRepoFile(t, "docker-compose.yml")
	for _, want := range []string{"pg_isready -h 127.0.0.1", "APP_ENV: production", `COOKIE_SECURE: "true"`, "TRUSTED_PROXIES: ${TRUSTED_PROXIES:-"} {
		if !strings.Contains(compose, want) {
			t.Errorf("docker-compose.yml lacks %q", want)
		}
	}
	if strings.Contains(compose, "APP_ENV: ${") {
		t.Error("APP_ENV must not be overridable in docker-compose.yml")
	}
}

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
