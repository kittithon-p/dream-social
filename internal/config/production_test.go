package config

import (
	"os"
	"path/filepath"
	"regexp"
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

// A stranger whose usual ports are taken (or who runs a second copy) must be able to move every published port.
func TestComposePortsCanBeChanged(t *testing.T) {
	fixed := regexp.MustCompile(`"(127\.0\.0\.1:)?\d+:\d+"`)
	for _, name := range []string{"docker-compose.yml", "docker-compose.dev.yml", "infrastructure/deployment/compose.local.yml"} {
		if m := fixed.FindString(readRepoFile(t, name)); m != "" {
			t.Errorf("%s publishes the fixed port %s: use ${NAME:-default}", name, m)
		}
	}
}

// With other ports the development seed must not talk to whatever runs on the usual ones.
func TestDevSeedFollowsConfiguredPorts(t *testing.T) {
	script := readRepoFile(t, "scripts/dev/seed-test-users.mjs")
	for _, want := range []string{"process.env.HTTP_ADDR", "process.env.DEV_MAIL_UI_PORT"} {
		if !strings.Contains(script, want) {
			t.Errorf("seed-test-users.mjs ignores %s", want)
		}
	}
}

// Backups happen only if somebody schedules them: the files to copy must run the scripts that exist, and check the result.
func TestBackupScheduleIsShipped(t *testing.T) {
	for _, name := range []string{"infrastructure/deployment/backup/dream-social.cron", "infrastructure/deployment/backup/dream-social-backup.service"} {
		content := readRepoFile(t, name)
		for _, script := range []string{"scripts/ops/backup.sh", "scripts/ops/check-backup.sh"} {
			if !strings.Contains(content, script) {
				t.Errorf("%s does not run %s", name, script)
			}
			if info, err := os.Stat(filepath.Join("..", "..", script)); err != nil || info.Mode()&0o111 == 0 {
				t.Errorf("%s is missing or not executable", script)
			}
		}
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
