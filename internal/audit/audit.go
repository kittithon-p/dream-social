// Package audit records who did what, from where. Entries are written in the same transaction as the change they
// describe, so a committed change always has its audit row.
package audit

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/logging"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Entry describes one auditable action. Action uses dotted names, e.g. "brand.create", "auth.login_failed".
type Entry struct {
	WorkspaceID *uuid.UUID
	BrandID     *uuid.UUID
	Action      string
	TargetType  string
	TargetID    string
	Metadata    map[string]any
	// ActorUserID overrides the principal (e.g. failed logins have no principal yet).
	ActorUserID *uuid.UUID
}

// Record inserts the entry using the request's principal, IP, user agent and request id. Sensitive metadata keys are
// redacted so tokens can never land in the audit trail.
func Record(ctx context.Context, q *store.Queries, userAgent string, e Entry) error {
	meta := map[string]any{}
	for k, v := range e.Metadata {
		if logging.IsSensitiveKey(k) {
			v = logging.Redacted
		}
		meta[k] = v
	}
	p := identity.PrincipalFrom(ctx)
	if p.IsMCP() {
		meta["oauth_client_id"] = p.MCPClientID
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	userAgent = httpx.CleanText(userAgent, 512) // a header: a broken byte must not lose the entry
	arg := store.InsertAuditLogParams{
		WorkspaceID: e.WorkspaceID, BrandID: e.BrandID, ActorType: "system", Action: e.Action, TargetType: e.TargetType,
		TargetID: e.TargetID, Ip: httpx.ClientIPPtr(ctx), UserAgent: userAgent, RequestID: httpx.RequestID(ctx), Metadata: raw,
	}
	switch {
	case p != nil && p.IsAPIKey():
		arg.ActorType = "api_key"
		keyID, userID := p.APIKeyID, p.UserID
		arg.ActorApiKeyID, arg.ActorUserID = &keyID, &userID
	case p.IsMCP():
		arg.ActorType = "mcp_oauth"
		userID := p.UserID
		arg.ActorUserID = &userID
	case p != nil:
		arg.ActorType = "user"
		userID := p.UserID
		arg.ActorUserID = &userID
	}
	if e.ActorUserID != nil {
		arg.ActorType, arg.ActorUserID = "user", e.ActorUserID
	}
	return q.InsertAuditLog(ctx, arg)
}
