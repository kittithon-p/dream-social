package rbac

import (
	"slices"

	"github.com/google/uuid"
)

// Access is the effective authority of the current principal inside one workspace. It is computed once per request
// by the workspace middleware and is the only input authorization checks may use.
type Access struct {
	WorkspaceID uuid.UUID
	RoleKey     string
	RoleName    string
	perms       map[string]struct{}
	AllBrands   bool
	BrandIDs    []uuid.UUID // meaningful only when AllBrands is false
	IsAIAgent   bool
}

// NewAccess builds an Access from a permission list.
func NewAccess(workspaceID uuid.UUID, roleKey, roleName string, perms []string, allBrands bool, brandIDs []uuid.UUID) *Access {
	set := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		set[p] = struct{}{}
	}
	return &Access{WorkspaceID: workspaceID, RoleKey: roleKey, RoleName: roleName, perms: set, AllBrands: allBrands, BrandIDs: brandIDs}
}

// Has reports whether the permission is granted.
func (a *Access) Has(perm string) bool {
	if a == nil {
		return false
	}
	_, ok := a.perms[perm]
	return ok
}

// Permissions returns the granted keys in catalog order.
func (a *Access) Permissions() []string {
	out := make([]string, 0, len(a.perms))
	for _, p := range AllPermissions {
		if a.Has(p) {
			out = append(out, p)
		}
	}
	return out
}

// CanAccessBrand enforces brand isolation for members restricted to specific brands.
func (a *Access) CanAccessBrand(id uuid.UUID) bool {
	if a == nil {
		return false
	}
	return a.AllBrands || slices.Contains(a.BrandIDs, id)
}

// BrandFilter returns nil when every brand is visible, otherwise the allowed brand ids (possibly empty).
func (a *Access) BrandFilter() []uuid.UUID {
	if a.AllBrands {
		return nil
	}
	return append([]uuid.UUID{}, a.BrandIDs...)
}

// Covers reports whether every permission in perms is granted (used to stop privilege escalation when assigning roles
// or API-key scopes: nobody may grant authority they do not hold).
func (a *Access) Covers(perms []string) bool {
	for _, p := range perms {
		if !a.Has(p) {
			return false
		}
	}
	return true
}

// MayInvite reports whether a member with this access may send an invitation to a role with these permissions and to
// these brands: the rules of creating one, asked again when the access of the sender changes.
func (a *Access) MayInvite(rolePerms []string, allBrands bool, brandIDs []uuid.UUID) bool {
	if !a.Has(PermMembersManage) || !a.Covers(rolePerms) {
		return false
	}
	if a.AllBrands {
		return true
	}
	return !allBrands && !slices.ContainsFunc(brandIDs, func(id uuid.UUID) bool { return !a.CanAccessBrand(id) })
}

// Intersect returns perms limited to those granted by a (used for API keys: scopes ∩ creator's live permissions).
func (a *Access) Intersect(perms []string) []string {
	out := []string{}
	for _, p := range perms {
		if a.Has(p) {
			out = append(out, p)
		}
	}
	return out
}

// IntersectBrands restricts brand visibility to both sides: nil means "all brands".
func IntersectBrands(a, b []uuid.UUID) []uuid.UUID {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	out := []uuid.UUID{}
	for _, id := range a {
		if slices.Contains(b, id) {
			out = append(out, id)
		}
	}
	return out
}
