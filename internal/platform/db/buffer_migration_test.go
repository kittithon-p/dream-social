package db_test

import (
	"context"
	"testing"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// Going back over 00050 with accounts connected through Buffer must leave nothing an old version would send, and going
// up again must bring them back as they were.
func TestBufferChannelDownKeepsRows(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	ws, err := q.CreateWorkspace(ctx, store.CreateWorkspaceParams{Name: "W", Slug: "w", Timezone: "UTC", Locale: "en", Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var brand string
	if err := pool.QueryRow(ctx, "INSERT INTO brands (workspace_id, name, slug) VALUES ($1, 'B', 'b') RETURNING id", ws.ID).Scan(&brand); err != nil {
		t.Fatal(err)
	}
	for _, a := range []struct {
		external string
		removed  bool
	}{{"kept", false}, {"gone", true}} {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, display_name, network_account_id, deleted_at)
			VALUES ($1, $2, 'buffer_ig', $3, 'A', '178', CASE WHEN $4 THEN now() END) RETURNING id`, ws.ID, brand, a.external, a.removed).Scan(&id); err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO social_credentials (workspace_id, social_account_id, auth_type) VALUES ($1, $2, 'api_key')", ws.ID, id)
	}
	rows := func() (out []string) {
		t.Helper()
		r, err := pool.Query(ctx, `SELECT a.external_account_id || ' ' || a.provider || ' ' || c.auth_type || ' ' || (a.deleted_at IS NOT NULL) || ' ' || a.capability_flags::text
			FROM social_accounts a JOIN social_credentials c ON c.social_account_id = a.id ORDER BY a.external_account_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		for r.Next() {
			var s string
			if err := r.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	for range 2 { // twice: Up must take back exactly what Down wrote
		if v, err := db.MigrateDown(ctx, pool); err != nil || v != 49 && v != 48 {
			t.Fatalf("down: v=%d err=%v", v, err)
		}
		down := rows()
		want := []string{
			`gone mock app_password true {"migration00050.buffer_ig": true}`,
			`kept mock app_password true {"migration00050.removed": true, "migration00050.buffer_ig": true}`,
		}
		if len(down) != 2 || down[0] != want[0] || down[1] != want[1] {
			t.Fatalf("after down: %q", down)
		}
		if _, err := db.MigrateUp(ctx, pool); err != nil {
			t.Fatal(err)
		}
		up := rows()
		if len(up) != 2 || up[0] != "gone buffer_ig api_key true {}" || up[1] != "kept buffer_ig api_key false {}" {
			t.Fatalf("after up: %q", up)
		}
	}
}
