package db_test

import (
	"context"
	"testing"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// Every migration must be reversible: down to zero and back up again.
func TestMigrationsRoundTrip(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	for {
		v, err := db.MigrateDown(ctx, pool)
		if err != nil {
			t.Fatalf("down: %v", err)
		}
		if v == 0 {
			break
		}
	}
	if v, err := db.MigrateUp(ctx, pool); err != nil || v < 2 {
		t.Fatalf("up again: v=%d err=%v", v, err)
	}
}
