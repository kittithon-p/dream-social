package server_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/db/migrations"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/server"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/mock"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// newPublishingEnv is newEnv with the publishing engine and the mock platform.
func newPublishingEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	key := bytes.Repeat([]byte{7}, 32)
	keys, err := security.NewKeyring(map[string][]byte{"v1": key}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := social.NewRegistry(true, mock.New())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	appURL, _ := url.Parse("http://app.test")
	cfg := &config.Config{Env: config.EnvTest, AppURL: appURL, SessionTTL: 24 * time.Hour, SessionIdleTTL: 12 * time.Hour,
		EncryptionKeys: map[string][]byte{"v1": key}, EncryptionActiveKey: "v1", AuditRetention: 24 * time.Hour}
	cfg.Publishing.AllowMockProvider = true
	engine := publishing.New(publishing.Deps{Pool: pool, Registry: reg, Credentials: publishing.KeyringCredentials{Keys: keys}, Log: log}, publishing.Options{})
	srv := httptest.NewServer(server.New(server.Deps{Cfg: cfg, Pool: pool, Keys: keys, Limiter: ratelimit.NewMemory(), Log: log, Version: "test",
		Registry: reg, Engine: posts.FromPublishing(engine)}))
	t.Cleanup(srv.Close)
	return &env{t: t, pool: pool, keys: keys, srv: srv}
}

// What a user saves on a brand is what scheduling enforces.
func TestBrandPublishingRulesAreEnforced(t *testing.T) {
	e := newPublishingEnv(t)
	_, ws := e.createUser("owner@example.com", "Owner", "WS")
	c := e.login("owner@example.com", testPassword)
	rules := func(interval, daily int) map[string]any {
		return map[string]any{"min_interval_minutes": interval, "daily_post_limit": daily, "reels_min_lead_minutes": 0, "duplicate_check": false, "block_expired_content": true}
	}
	brand := data[map[string]any](t, c.do("POST", wsPath(ws, "/brands"), map[string]any{"name": "Example", "timezone": "UTC", "publishing_rules": rules(30, 0)}).expect(t, 201))["id"].(string)
	account := data[map[string]any](t, c.do("POST", wsPath(ws, "/social-accounts/mock"), map[string]any{"brand_id": brand, "display_name": "Mock"}).expect(t, 201))["id"].(string)

	// schedule creates an approved post with the same text each time (duplicate_check is off) and schedules it.
	day := time.Now().UTC().AddDate(0, 0, 2).Truncate(24 * time.Hour)
	post := func() string {
		id := data[map[string]any](t, c.do("POST", wsPath(ws, "/posts"), map[string]any{"brand_id": brand, "caption": "same text",
			"targets": []map[string]any{{"social_account_id": account}}}).expect(t, 201))["post"].(map[string]any)["id"].(string)
		c.do("POST", wsPath(ws, "/posts/"+id+"/submit"), nil).expect(t, 200)
		c.do("POST", wsPath(ws, "/posts/"+id+"/approve"), nil).expect(t, 200)
		return id
	}
	schedule := func(id string, at time.Time) resp {
		return c.do("POST", wsPath(ws, "/posts/"+id+"/schedule"), map[string]any{"mode": "at", "at": at.Format(time.RFC3339)})
	}
	refused := func(r resp, code string) {
		t.Helper()
		if r.Status != 422 || !strings.Contains(string(r.Body), code) {
			t.Fatalf("want %s: %d %s", code, r.Status, r.Body)
		}
	}
	first := day.Add(16*time.Hour + 30*time.Minute)
	schedule(post(), first).expect(t, 200)
	schedule(post(), first.Add(40*time.Minute)).expect(t, 200) // 30 minute interval

	// An override for this account must survive brand edits.
	ctx := context.Background()
	other := data[map[string]any](t, c.do("POST", wsPath(ws, "/social-accounts/mock"), map[string]any{"brand_id": brand, "display_name": "Other"}).expect(t, 201))["id"].(string)
	if _, err := e.pool.Exec(ctx, `INSERT INTO posting_rules (workspace_id, brand_id, social_account_id, min_interval_minutes) VALUES ($1, $2, $3, 7)`, ws, brand, other); err != nil {
		t.Fatal(err)
	}

	c.do("PATCH", wsPath(ws, "/brands/"+brand), map[string]any{"publishing_rules": rules(60, 0)}).expect(t, 200)
	third := post()
	refused(schedule(third, first.Add(80*time.Minute)), "min_interval")

	// Daily limit 1: 18:30 UTC is the same UTC day as the first posts, but the next day in a zone at UTC+7.
	c.do("PATCH", wsPath(ws, "/brands/"+brand), map[string]any{"publishing_rules": rules(60, 2)}).expect(t, 200)
	next := first.Add(2 * time.Hour)
	refused(schedule(third, next), "daily_limit")
	c.do("PATCH", wsPath(ws, "/brands/"+brand), map[string]any{"timezone": "Asia/Bangkok"}).expect(t, 200)
	schedule(third, next).expect(t, 200)

	var override, window int
	var tz string
	if err := e.pool.QueryRow(ctx, "SELECT min_interval_minutes FROM posting_rules WHERE social_account_id = $1", other).Scan(&override); err != nil || override != 7 {
		t.Fatalf("override = %d %v", override, err)
	}

	// Migration 00012 brings rows that drifted before this fix back in line.
	if _, err := e.pool.Exec(ctx, "UPDATE posting_rules SET min_interval_minutes = 999, timezone = 'UTC', duplicate_window_days = 30 WHERE brand_id = $1 AND social_account_id IS NULL", brand); err != nil {
		t.Fatal(err)
	}
	sql, err := migrations.FS.ReadFile("00012_posting_rules_and_timezones.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, statement, _ := strings.Cut(string(sql), "INSERT INTO posting_rules")
	statement, _, _ = strings.Cut(statement, ";")
	if _, err := e.pool.Exec(ctx, "INSERT INTO posting_rules"+statement); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, "SELECT min_interval_minutes, duplicate_window_days, timezone FROM posting_rules WHERE brand_id = $1 AND social_account_id IS NULL", brand).
		Scan(&override, &window, &tz); err != nil || override != 60 || window != 0 || tz != "Asia/Bangkok" {
		t.Fatalf("resync = %d %d %s %v", override, window, tz, err)
	}
}
