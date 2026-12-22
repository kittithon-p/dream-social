// Package identity carries the authenticated principal and workspace access through request contexts.
package identity

import (
	"context"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/rbac"
)

// Principal kinds.
const (
	KindUser   = "user"
	KindAPIKey = "api_key"
	KindMCP    = "mcp_oauth"
)

// Principal is whoever made the request: a signed-in user (session cookie), an API key (Bearer token) or an AI client
// acting for a user through MCP (OAuth token).
type Principal struct {
	Kind         string
	UserID       uuid.UUID // for API keys: the key's creator, whose live permissions cap the key
	Email        string
	DisplayName  string
	Locale       string
	Timezone     string
	IsSuperAdmin bool
	SessionID    uuid.UUID

	APIKeyID          uuid.UUID
	APIKeyName        string
	APIKeyWorkspaceID uuid.UUID
	APIKeyScopes      []string
	APIKeyBrandIDs    []uuid.UUID // nil = all brands
	IsAIAgent         bool

	MCPClientID string // KindMCP only: the OAuth client acting for UserID
}

// IsAPIKey reports whether the request was authenticated with an API key.
func (p *Principal) IsAPIKey() bool { return p != nil && p.Kind == KindAPIKey }

// IsMCP reports whether an AI client is acting for the user through MCP.
func (p *Principal) IsMCP() bool { return p != nil && p.Kind == KindMCP }

// IsSessionUser reports whether a person signed in with a browser session made the request. Account and administration
// actions require it, so that new principal kinds are refused by default.
func (p *Principal) IsSessionUser() bool { return p != nil && p.Kind == KindUser }

// IdempotencyScope namespaces idempotency keys per principal.
func (p *Principal) IdempotencyScope() string {
	if p.IsAPIKey() {
		return "key:" + p.APIKeyID.String()
	}
	if p.IsMCP() {
		return "mcp:" + p.MCPClientID + ":" + p.UserID.String()
	}
	return "user:" + p.UserID.String()
}

type ctxKey int

const (
	principalKey ctxKey = iota
	accessKey
)

// WithPrincipal stores p in ctx.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// PrincipalFrom returns the principal, or nil for anonymous requests.
func PrincipalFrom(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey).(*Principal)
	return p
}

// WithAccess stores the workspace access in ctx.
func WithAccess(ctx context.Context, a *rbac.Access) context.Context {
	return context.WithValue(ctx, accessKey, a)
}

// AccessFrom returns the workspace access resolved for this request, or nil outside workspace routes.
func AccessFrom(ctx context.Context) *rbac.Access {
	a, _ := ctx.Value(accessKey).(*rbac.Access)
	return a
}
