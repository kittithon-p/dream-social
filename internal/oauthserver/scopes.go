// Package oauthserver is the OAuth 2.1 authorization server Dream Social runs for MCP clients (ChatGPT, Claude).
//
// Clients are public (PKCE S256 only, token_endpoint_auth_method "none") and register through a Client ID Metadata
// Document (CIMD, preferred) or Dynamic Client Registration (RFC 7591, fallback). Access and refresh tokens are opaque
// random strings stored only as SHA-256 digests; refresh tokens rotate on every use and re-using a rotated refresh token
// revokes the whole token family. A grant is bound to one user, one workspace, an optional brand subset, a set of
// scopes and the MCP resource (RFC 8707 audience). Scopes are a ceiling: every MCP call still re-evaluates the user's
// live RBAC permissions and brand access.
package oauthserver

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// OAuth scopes (MCP_SPECIFICATION §3.3). They do not nest: each one is checked on its own.
const (
	ScopeRead     = "social:read"
	ScopeDraft    = "social:draft"
	ScopeSchedule = "social:schedule"
	ScopeApprove  = "social:approve"
	ScopePublish  = "social:publish"
	ScopeDelete   = "social:delete"
	// ScopeOfflineAccess is accepted (and ignored: refresh tokens are always issued) because ChatGPT and Claude request
	// it when the authorization server metadata lists it.
	ScopeOfflineAccess = "offline_access"
)

// Scopes lists every resource scope in display order.
var Scopes = []string{ScopeRead, ScopeDraft, ScopeSchedule, ScopeApprove, ScopePublish, ScopeDelete}

// DefaultScopes are pre-selected on the consent screen.
var DefaultScopes = []string{ScopeRead, ScopeDraft}

// HighImpactScopes are never pre-selected for an AI client: the user must tick them explicitly and hold the matching
// permission (posts.approve / posts.publish).
var HighImpactScopes = []string{ScopeApprove, ScopePublish}

// ScopePermissions maps each scope to the RBAC permissions it can unlock. A tool still needs its own permission; a
// user may grant a scope when they hold at least one of its permissions.
var ScopePermissions = map[string][]string{
	ScopeRead: {rbac.PermWorkspaceRead, rbac.PermBrandsRead, rbac.PermSocialAccountsRead, rbac.PermPostsRead, rbac.PermMediaRead,
		rbac.PermAnalyticsRead, rbac.PermAutomationRead},
	ScopeDraft:    {rbac.PermPostsDraft, rbac.PermMediaManage, rbac.PermAiUse, rbac.PermAutomationManage},
	ScopeSchedule: {rbac.PermPostsSchedule, rbac.PermQueueControl, rbac.PermAutomationManage},
	ScopeApprove:  {rbac.PermPostsApprove},
	ScopePublish:  {rbac.PermPostsPublish},
	ScopeDelete:   {rbac.PermPostsDelete},
}

// IsScope reports whether s is a known resource scope.
func IsScope(s string) bool { return slices.Contains(Scopes, s) }

// ScopeAllowed reports whether the user's role may grant scope (holds at least one of its permissions).
func ScopeAllowed(a *rbac.Access, scope string) bool {
	for _, p := range ScopePermissions[scope] {
		if a.Has(p) {
			return true
		}
	}
	return false
}

// ErrNoAccess means the user is not an active member of the workspace (or it does not exist).
var ErrNoAccess = errors.New("oauthserver: no access to workspace")

// LoadAccess computes the user's live access to a workspace exactly like workspace.Resolve does for session users:
// an active membership, the role's permissions and the member's brand restriction.
func LoadAccess(ctx context.Context, q *store.Queries, wsID, userID uuid.UUID) (*rbac.Access, error) {
	if _, err := q.GetWorkspace(ctx, wsID); db.IsNotFound(err) {
		return nil, ErrNoAccess
	} else if err != nil {
		return nil, err
	}
	m, err := q.GetMembership(ctx, store.GetMembershipParams{WorkspaceID: wsID, UserID: userID})
	if db.IsNotFound(err) || (err == nil && m.Status != "active") {
		return nil, ErrNoAccess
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

// RestrictBrands narrows access to the grant's brands (nil = no extra restriction).
func RestrictBrands(a *rbac.Access, grantBrands []uuid.UUID) {
	if grantBrands == nil {
		return
	}
	brands := rbac.IntersectBrands(a.BrandFilter(), grantBrands)
	a.AllBrands, a.BrandIDs = false, brands
}

// RestrictScopes returns a copy of a holding only the permissions the scopes can unlock, marked as an AI agent. A scope
// is a ceiling: it never adds a permission the user's role lacks.
func RestrictScopes(a *rbac.Access, scopes []string) *rbac.Access {
	var unlocked []string
	for _, sc := range scopes {
		unlocked = append(unlocked, ScopePermissions[sc]...)
	}
	out := rbac.NewAccess(a.WorkspaceID, a.RoleKey, a.RoleName, a.Intersect(unlocked), a.AllBrands, a.BrandIDs)
	out.IsAIAgent = true
	return out
}

func uniqueStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
