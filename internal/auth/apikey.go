package auth

import (
	"context"
	"math"
	"net/http"
	"strconv"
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

// authenticateAPIKey also writes the RateLimit headers of the key into header.
func (s *Service) authenticateAPIKey(ctx context.Context, authz string, header http.Header) (*identity.Principal, error) {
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
	if err := s.limitAPIKey(ctx, key.ID.String(), header); err != nil {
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

// limitAPIKey counts a request of a key and tells the caller where it stands. Like every limit it fails open.
func (s *Service) limitAPIKey(ctx context.Context, key string, header http.Header) error {
	rule := ruleAPIKey
	if s.Cfg != nil && s.Cfg.APIKeyRateLimit > 0 {
		rule.Max = s.Cfg.APIKeyRateLimit
	}
	res, err := s.Limiter.Allow(ctx, rule, key)
	if err != nil {
		s.Log.WarnContext(ctx, "rate limiter unavailable", "rule", rule.Name, "err", err)
		return nil
	}
	reset := int(math.Ceil(res.Reset.Seconds()))
	header.Set("RateLimit-Limit", strconv.Itoa(rule.Max))
	header.Set("RateLimit-Remaining", strconv.Itoa(res.Remaining))
	header.Set("RateLimit-Reset", strconv.Itoa(reset))
	if !res.Allowed {
		e := httpx.TooManyRequests("too many requests for this API key")
		e.RetryAfter = int(math.Ceil(res.RetryAfter.Seconds()))
		return e
	}
	return nil
}
