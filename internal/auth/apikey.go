package auth

import (
	"context"
	"strings"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
)

// API keys look like "dsk_<prefix>_<secret>": the prefix is a public lookup id, only SHA-256(secret) is stored.
const apiKeyScheme = "dsk"

// NewAPIKeyToken returns (prefix, secret, full token).
func NewAPIKeyToken() (prefix, secret, token string) {
	prefix = strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(security.RandomToken(9)))
	if len(prefix) > 10 {
		prefix = prefix[:10]
	}
	secret = security.RandomToken(32)
	return prefix, secret, apiKeyScheme + "_" + prefix + "_" + secret
}

// ParseAPIKeyToken splits a token; ok is false for anything malformed.
func ParseAPIKeyToken(token string) (prefix, secret string, ok bool) {
	scheme, rest, found := strings.Cut(token, "_")
	if !found || scheme != apiKeyScheme {
		return "", "", false
	}
	prefix, secret, found = strings.Cut(rest, "_")
	if !found || len(prefix) < 6 || len(prefix) > 16 || len(secret) < 32 || len(secret) > 128 {
		return "", "", false
	}
	return prefix, secret, true
}

var errBadAPIKey = httpx.Unauthorized("invalid_api_key", "the API key is invalid, expired or revoked")

func (s *Service) authenticateAPIKey(ctx context.Context, authz string) (*identity.Principal, error) {
	scheme, token, ok := strings.Cut(authz, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return nil, httpx.Unauthorized("invalid_authorization", "use Authorization: Bearer <api key>")
	}
	prefix, secret, ok := ParseAPIKeyToken(strings.TrimSpace(token))
	if !ok {
		return nil, errBadAPIKey
	}
	q := s.q()
	key, err := q.GetActiveAPIKeyByPrefix(ctx, prefix)
	if db.IsNotFound(err) {
		return nil, errBadAPIKey
	}
	if err != nil {
		return nil, err
	}
	if !security.EqualConstantTime(security.HashToken(secret), key.SecretHash) {
		return nil, errBadAPIKey
	}
	if err := s.limit(ctx, ruleAPIKey, key.ID.String()); err != nil {
		return nil, err
	}
	creator, err := q.GetUserByID(ctx, key.CreatedBy)
	if db.IsNotFound(err) || (err == nil && creator.Status != "active") {
		return nil, errBadAPIKey // keys die with their creator's account
	}
	if err != nil {
		return nil, err
	}
	_ = q.TouchAPIKey(ctx, key.ID)
	return &identity.Principal{
		Kind: identity.KindAPIKey, UserID: creator.ID, Email: creator.Email, DisplayName: creator.DisplayName, Locale: creator.Locale,
		Timezone: creator.Timezone, APIKeyID: key.ID, APIKeyName: key.Name, APIKeyWorkspaceID: key.WorkspaceID,
		APIKeyScopes: key.Scopes, APIKeyBrandIDs: key.BrandIds, IsAIAgent: key.IsAiAgent,
	}, nil
}
