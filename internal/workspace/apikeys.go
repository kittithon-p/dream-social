package workspace

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// APIKeyDTO is the API view of a key; the secret is returned once, at creation.
type APIKeyDTO struct {
	ID         uuid.UUID   `json:"id"`
	Name       string      `json:"name"`
	Prefix     string      `json:"prefix"`
	Scopes     []string    `json:"scopes"`
	BrandIDs   []uuid.UUID `json:"brand_ids"`
	IsAIAgent  bool        `json:"is_ai_agent"`
	ExpiresAt  *time.Time  `json:"expires_at"`
	LastUsedAt *time.Time  `json:"last_used_at"`
	RevokedAt  *time.Time  `json:"revoked_at"`
	CreatedAt  time.Time   `json:"created_at"`
}

func toAPIKeyDTO(k store.ApiKey) APIKeyDTO {
	return APIKeyDTO{ID: k.ID, Name: k.Name, Prefix: "dsk_" + k.Prefix, Scopes: k.Scopes, BrandIDs: k.BrandIds, IsAIAgent: k.IsAiAgent, ExpiresAt: k.ExpiresAt, LastUsedAt: k.LastUsedAt, RevokedAt: k.RevokedAt, CreatedAt: k.CreatedAt}
}

// aiAgentForbiddenScopes can never be granted to a key flagged as an AI agent: approval and publishing need a human
// unless a later, explicit per-brand policy allows it (master prompt §6.9, §10).
var aiAgentForbiddenScopes = []string{rbac.PermPostsApprove, rbac.PermPostsPublish, rbac.PermMembersManage, rbac.PermRolesManage, rbac.PermApiKeysManage, rbac.PermWorkspaceDelete, rbac.PermBillingManage}

func (s *Service) handleListAPIKeys(w http.ResponseWriter, r *http.Request) error {
	a := identity.AccessFrom(r.Context())
	rows, err := s.q().ListAPIKeys(r.Context(), a.WorkspaceID)
	if err != nil {
		return err
	}
	out := make([]APIKeyDTO, 0, len(rows))
	for _, k := range rows {
		out = append(out, toAPIKeyDTO(k))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type createAPIKeyRequest struct {
	Name          string      `json:"name"`
	Scopes        []string    `json:"scopes"`
	BrandIDs      []uuid.UUID `json:"brand_ids"`
	IsAIAgent     bool        `json:"is_ai_agent"`
	ExpiresInDays *int        `json:"expires_in_days"`
}

func (s *Service) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) error {
	var req createAPIKeyRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	req.Name = strings.TrimSpace(req.Name)
	v := httpx.Validation{}
	v.Check(validText(req.Name, 1, 80), "name", "must be 1-80 characters")
	v.Check(len(req.Scopes) > 0, "scopes", "select at least one scope")
	for _, sc := range req.Scopes {
		if !rbac.IsKnown(sc) {
			v.Add("scopes", "unknown scope "+sc)
		}
		if req.IsAIAgent {
			for _, bad := range aiAgentForbiddenScopes {
				if sc == bad {
					v.Add("scopes", sc+" cannot be granted to an AI agent key")
				}
			}
		}
	}
	var expires *time.Time
	if req.ExpiresInDays != nil {
		v.Check(*req.ExpiresInDays >= 1 && *req.ExpiresInDays <= 3650, "expires_in_days", "must be 1-3650")
		t := time.Now().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expires = &t
	}
	if err := v.Err(); err != nil {
		return err
	}
	if !a.Covers(req.Scopes) {
		return httpx.Forbidden("scope_escalation", "an API key cannot have scopes you do not have")
	}
	var brandIDs []uuid.UUID // nil = all brands
	if req.BrandIDs != nil {
		brandIDs = req.BrandIDs
	} else if !a.AllBrands {
		brandIDs = a.BrandFilter()
	}
	prefix, secret, token := auth.NewAPIKeyToken()
	var key store.ApiKey
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if brandIDs != nil {
			if len(brandIDs) == 0 {
				return httpx.Validation{"brand_ids": "select at least one brand or omit for all brands"}.Err()
			}
			if err := validBrandIDs(r, q, a, brandIDs); err != nil {
				return err
			}
		}
		var err error
		key, err = q.CreateAPIKey(ctx, store.CreateAPIKeyParams{WorkspaceID: a.WorkspaceID, Name: req.Name, Prefix: prefix, SecretHash: security.HashToken(secret),
			Scopes: req.Scopes, BrandIds: brandIDs, IsAiAgent: req.IsAIAgent, CreatedBy: p.UserID, ExpiresAt: expires})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "api_key.create", TargetType: "api_key", TargetID: key.ID.String(),
			Metadata: map[string]any{"name": key.Name, "scopes": key.Scopes, "is_ai_agent": key.IsAiAgent}})
	})
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusCreated, map[string]any{"api_key": toAPIKeyDTO(key), "token": token})
	return nil
}

func (s *Service) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, ok := urlUUID(r, "keyID")
	if !ok {
		return httpx.NotFound("api key not found")
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		n, err := q.RevokeAPIKey(ctx, store.RevokeAPIKeyParams{WorkspaceID: a.WorkspaceID, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("api key not found")
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "api_key.revoke", TargetType: "api_key", TargetID: id.String()}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
