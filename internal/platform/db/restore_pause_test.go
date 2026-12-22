package db_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// restore.sh runs this statement on a restored database so that nothing publishes before a person has looked.
func TestRestorePausesAllPublishing(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "ops", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !strings.Contains(read("restore.sh"), "< scripts/ops/pause-after-restore.sql") {
		t.Fatal("restore.sh does not run the pause")
	}
	q := store.New(pool)
	ws, err := q.CreateWorkspace(ctx, store.CreateWorkspaceParams{Name: "W", Slug: "w", Timezone: "UTC", Locale: "en", Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // restoring twice leaves one pause
		if _, err := pool.Exec(ctx, read("pause-after-restore.sql")); err != nil {
			t.Fatal(err)
		}
	}
	pauses, err := q.ListActivePauses(ctx, ws.ID)
	if err != nil || len(pauses) != 1 || !pauses[0].IsEmergency || pauses[0].BrandID != nil {
		t.Fatalf("pauses = %+v, %v", pauses, err)
	}
}
