package rbac_test

import (
	"context"
	"slices"
	"testing"

	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

// The Go catalog and the seed migration must describe the same permissions and system roles.
func TestCatalogMatchesDatabase(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	perms, err := q.ListPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var dbKeys []string
	for _, p := range perms {
		dbKeys = append(dbKeys, p.Key)
	}
	goKeys := slices.Clone(rbac.AllPermissions)
	slices.Sort(dbKeys)
	slices.Sort(goKeys)
	if !slices.Equal(dbKeys, goKeys) {
		t.Fatalf("permission drift:\n db=%v\n go=%v", dbKeys, goKeys)
	}
	roles, err := q.ListRolesForWorkspace(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != len(rbac.SystemRoles) {
		t.Fatalf("system roles: db=%d go=%d", len(roles), len(rbac.SystemRoles))
	}
	for _, r := range roles {
		want := slices.Clone(rbac.SystemRoles[r.Key])
		slices.Sort(want)
		if !slices.Equal(r.PermissionKeys, want) {
			t.Errorf("role %s drift:\n db=%v\n go=%v", r.Key, r.PermissionKeys, want)
		}
	}
}
