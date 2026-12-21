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

func TestBootstrapCreatesOwnerAndDefaultBrandsOnce(t *testing.T) {
	pool := testdb.New(t)
	rt := &app.Runtime{Cfg: &config.Config{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Pool: pool}
	env := map[string]string{"BOOTSTRAP_EMAIL": "Owner@SunnyBooks.com", "BOOTSTRAP_PASSWORD": "a long enough passphrase"}
	getenv := func(k string) string { return env[k] }
	if err := bootstrap(context.Background(), rt, getenv); err != nil {
		t.Fatal(err)
	}
	q := store.New(pool)
	u, err := q.GetUserByEmail(context.Background(), "owner@sunnybooks.com")
	if err != nil || !u.IsSuperAdmin {
		t.Fatalf("owner: %+v %v", u, err)
	}
	ws, err := q.ListWorkspacesForUser(context.Background(), u.ID)
	if err != nil || len(ws) != 1 || ws[0].RoleKey != "owner" {
		t.Fatalf("workspaces: %+v %v", ws, err)
	}
	brands, err := q.ListBrands(context.Background(), store.ListBrandsParams{WorkspaceID: ws[0].ID})
	if err != nil || len(brands) != 2 || brands[0].Name != "Green4Living" || brands[1].Name != "SunnyBooks" {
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
