// Package workspace implements tenancy: workspaces, brands, websites, members, invitations, custom roles, API keys
// and the activity log. Every handler runs behind Resolve, which computes the caller's rbac.Access for the workspace in
// the URL; handlers authorize exclusively through that Access.
package workspace

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Service holds handler dependencies.
type Service struct {
	Pool   *pgxpool.Pool
	Keys   *security.Keyring
	AppURL string
	// Extra mounts additional workspace-scoped routes behind Resolve (set by internal/server).
	Extra func(r chi.Router)
	// Plans holds the limits of a hosted installation; nil (the normal case) allows everything.
	Plans *plans.Guard
	// OnBrandArchive runs in the transaction that archives a brand, or makes it active again (set by internal/server).
	OnBrandArchive func(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID, archived bool) error
	// BillingOn says a payment provider is configured.
	BillingOn bool
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

// errNoWorkspace is returned for unknown workspaces AND for workspaces the caller cannot see, so ids cannot be probed.
var errNoWorkspace = httpx.NotFound("workspace not found")

// Resolve loads the caller's access to {workspaceID}. Rules:
//   - session users need an active membership; their role's permissions apply, limited to their brands
//   - API keys only work in their own workspace; effective permissions = key scopes ∩ the creator's live
//     permissions, and brands = key brands ∩ creator brands (a key can never outgrow the person who made it)
//   - super admins get no implicit access to tenant data (break-glass is an explicit, audited membership)
func (s *Service) Resolve(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		p := identity.PrincipalFrom(ctx)
		wsID, err := uuid.Parse(chi.URLParam(r, "workspaceID"))
		if err != nil || p == nil {
			httpx.WriteError(w, r, errNoWorkspace)
			return
		}
		if p.IsMCP() {
			// MCP grants are resolved by the MCP server, which limits them to the consented scopes and brands. The REST
			// routes would hand them the user's whole role.
			httpx.WriteError(w, r, httpx.Forbidden("session_required", "MCP access tokens cannot call the REST API"))
			return
		}
		if p.IsAPIKey() && p.APIKeyWorkspaceID != wsID {
			httpx.WriteError(w, r, errNoWorkspace)
			return
		}
		access, err := s.memberAccess(r, s.q(), wsID, p.UserID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if p.IsAPIKey() {
			access = rbac.NewAccess(wsID, "api_key", p.APIKeyName, access.Intersect(p.APIKeyScopes), true, nil)
			creatorBrands := s.creatorBrandFilter(r, wsID, p.UserID)
			if brands := rbac.IntersectBrands(creatorBrands, p.APIKeyBrandIDs); brands != nil {
				access.AllBrands, access.BrandIDs = false, brands
			}
			access.IsAIAgent = p.IsAIAgent
			// Requests of programs count against the plan; people in the browser do not.
			if err := s.Plans.APICall(ctx, s.q(), wsID); err != nil {
				httpx.WriteError(w, r, err)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(identity.WithAccess(ctx, access)))
	})
}

func (s *Service) memberAccess(r *http.Request, q *store.Queries, wsID, userID uuid.UUID) (*rbac.Access, error) {
	ctx := r.Context()
	if _, err := q.GetWorkspace(ctx, wsID); db.IsNotFound(err) {
		return nil, errNoWorkspace
	} else if err != nil {
		return nil, err
	}
	m, err := q.GetMembership(ctx, store.GetMembershipParams{WorkspaceID: wsID, UserID: userID})
	if db.IsNotFound(err) || (err == nil && m.Status != "active") {
		return nil, errNoWorkspace
	}
	if err != nil {
		return nil, err
	}
	perms, err := q.ListRolePermissionKeys(ctx, m.RoleID)
	if err != nil {
		return nil, err
	}
	var brands []uuid.UUID
	if !m.AllBrands {
		if brands, err = q.ListMemberBrandIDs(ctx, m.ID); err != nil {
			return nil, err
		}
	}
	return rbac.NewAccess(wsID, m.RoleKey, m.RoleName, perms, m.AllBrands, brands), nil
}

func (s *Service) creatorBrandFilter(r *http.Request, wsID, userID uuid.UUID) []uuid.UUID {
	a, err := s.memberAccess(r, s.q(), wsID, userID)
	if err != nil {
		return []uuid.UUID{}
	}
	return a.BrandFilter()
}

// Require returns middleware that demands one permission.
func Require(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !identity.AccessFrom(r.Context()).Has(perm) {
				httpx.WriteError(w, r, forbidden(perm))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireSession blocks API keys from administrative endpoints (team, roles, keys): an AI agent must never be able to
// mint keys or change memberships, whatever scopes it was given.
func RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !identity.PrincipalFrom(r.Context()).IsSessionUser() {
			httpx.WriteError(w, r, httpx.Forbidden("session_required", "API keys cannot manage the team, roles or API keys"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func forbidden(perm string) error {
	e := httpx.Forbidden("forbidden", "you do not have permission for this action")
	e.Details = map[string]string{"required_permission": perm}
	return e
}

func urlUUID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	return id, err == nil
}
