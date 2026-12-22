package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/kittithon-p/dream-social/internal/app"
	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

func TestBootstrapCreatesOwnerAndNamedBrandsOnce(t *testing.T) {
	pool := testdb.New(t)
	rt := &app.Runtime{Cfg: &config.Config{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Pool: pool}
	env := map[string]string{"BOOTSTRAP_EMAIL": "Owner@Example.com", "BOOTSTRAP_PASSWORD": "a long enough passphrase",
		"BOOTSTRAP_BRANDS": "North Cafe, South Studio", "BOOTSTRAP_TIMEZONE": "Asia/Bangkok", "BOOTSTRAP_LOCALE": "th"}
	getenv := func(k string) string { return env[k] }
	if err := bootstrap(context.Background(), rt, getenv); err != nil {
		t.Fatal(err)
	}
	q := store.New(pool)
	u, err := q.GetUserByEmail(context.Background(), "owner@example.com")
	if err != nil || !u.IsSuperAdmin || u.Timezone != "Asia/Bangkok" || u.Locale != "th" {
		t.Fatalf("owner: %+v %v", u, err)
	}
	ws, err := q.ListWorkspacesForUser(context.Background(), u.ID)
	if err != nil || len(ws) != 1 || ws[0].RoleKey != "owner" {
		t.Fatalf("workspaces: %+v %v", ws, err)
	}
	brands, err := q.ListBrands(context.Background(), store.ListBrandsParams{WorkspaceID: ws[0].ID})
	if err != nil || len(brands) != 2 || brands[0].Name != "North Cafe" || brands[1].Name != "South Studio" || brands[0].Color == brands[1].Color {
		t.Fatalf("brands: %+v %v", brands, err)
	}
	if err := bootstrap(context.Background(), rt, getenv); err == nil {
		t.Fatal("second bootstrap must refuse")
	}
	env["BOOTSTRAP_PASSWORD"] = "short"
	if err := bootstrap(context.Background(), rt, getenv); err == nil {
		t.Fatal("weak password must be rejected")
	}
}

func TestBootstrapDefaultsAreNeutral(t *testing.T) {
	pool := testdb.New(t)
	rt := &app.Runtime{Cfg: &config.Config{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Pool: pool}
	env := map[string]string{"BOOTSTRAP_EMAIL": "owner@example.com", "BOOTSTRAP_PASSWORD": "a long enough passphrase", "BOOTSTRAP_TIMEZONE": "Nowhere/City"}
	getenv := func(k string) string { return env[k] }
	if err := bootstrap(context.Background(), rt, getenv); err == nil {
		t.Fatal("unknown time zone must be rejected")
	}
	delete(env, "BOOTSTRAP_TIMEZONE")
	if err := bootstrap(context.Background(), rt, getenv); err != nil {
		t.Fatal(err)
	}
	q := store.New(pool)
	u, err := q.GetUserByEmail(context.Background(), "owner@example.com")
	if err != nil || u.Timezone != "UTC" || u.Locale != "en" {
		t.Fatalf("owner: %+v %v", u, err)
	}
	ws, err := q.ListWorkspacesForUser(context.Background(), u.ID)
	if err != nil || len(ws) != 1 {
		t.Fatalf("workspaces: %+v %v", ws, err)
	}
	if brands, err := q.ListBrands(context.Background(), store.ListBrandsParams{WorkspaceID: ws[0].ID}); err != nil || len(brands) != 0 {
		t.Fatalf("no brand may be created by default: %+v %v", brands, err)
	}
}
