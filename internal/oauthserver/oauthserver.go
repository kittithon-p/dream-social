package oauthserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
)

// Defaults (MCP_SPECIFICATION §3.2 as assigned for Phase 4).
const (
	DefaultAccessTTL  = time.Hour
	DefaultRefreshTTL = 30 * 24 * time.Hour
	DefaultCodeTTL    = 60 * time.Second
	// MCPPath is the path of the protected resource on the issuer origin.
	MCPPath = "/mcp"
)

// Rate-limit rules (MCP_SPECIFICATION §8).
var (
	ruleToken     = ratelimit.Rule{Name: "oauth_token", Max: 30, Window: time.Minute}
	ruleAuthorize = ratelimit.Rule{Name: "oauth_authorize", Max: 20, Window: time.Minute}
	ruleRegister  = ratelimit.Rule{Name: "oauth_register", Max: 10, Window: time.Hour}
)

// Config configures the authorization server.
type Config struct {
	// Issuer is APP_URL without a trailing slash, e.g. https://social.sunnybooks.com.
	Issuer string
	// ConsentPath is the web page that renders the consent screen (default /oauth/consent).
	ConsentPath string
	AccessTTL   time.Duration
	RefreshTTL  time.Duration
	CodeTTL     time.Duration
}

func (c *Config) defaults() {
	c.Issuer = strings.TrimRight(c.Issuer, "/")
	if c.ConsentPath == "" {
		c.ConsentPath = "/oauth/consent"
	}
	if c.AccessTTL <= 0 {
		c.AccessTTL = DefaultAccessTTL
	}
	if c.RefreshTTL <= 0 {
		c.RefreshTTL = DefaultRefreshTTL
	}
	if c.CodeTTL <= 0 {
		c.CodeTTL = DefaultCodeTTL
	}
}

// Resource is the canonical MCP resource URI (token audience), e.g. https://social.sunnybooks.com/mcp.
func (c Config) Resource() string { return c.Issuer + MCPPath }

// ResourceMetadataURL is the RFC 9728 metadata URL advertised in WWW-Authenticate challenges.
func (c Config) ResourceMetadataURL() string {
	return c.Issuer + "/.well-known/oauth-protected-resource" + MCPPath
}

// Fetcher downloads Client ID Metadata Documents. *safehttp.Client implements it (SSRF-safe, size-capped).
type Fetcher interface {
	Get(ctx context.Context, rawURL string) (*safehttp.Response, error)
}

// Service implements the authorization server endpoints and token verification.
type Service struct {
	Pool    *pgxpool.Pool
	Cfg     Config
	Limiter ratelimit.Limiter // nil disables rate limiting (tests)
	Fetcher Fetcher           // nil disables CIMD
	Now     func() time.Time
}

// New builds the service. fetcher may be nil to disable CIMD (DCR keeps working).
func New(pool *pgxpool.Pool, cfg Config, limiter ratelimit.Limiter, fetcher Fetcher) *Service {
	cfg.defaults()
	return &Service{Pool: pool, Cfg: cfg, Limiter: limiter, Fetcher: fetcher, Now: time.Now}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// PublicRoutes mounts the endpoints MCP clients call directly on the root router (no session, no CSRF):
// discovery metadata, the browser-facing authorize redirect, token, registration and revocation.
func (s *Service) PublicRoutes(r chi.Router) {
	r.Get("/.well-known/oauth-authorization-server", s.handleASMetadata)
	r.Get("/.well-known/oauth-protected-resource", s.HandleProtectedResourceMetadata)
	r.Get("/.well-known/oauth-protected-resource"+MCPPath, s.HandleProtectedResourceMetadata)
	r.Get("/oauth/authorize", s.handleAuthorizeRedirect)
	r.Post("/oauth/token", s.handleToken)
	r.Post("/oauth/register", s.handleRegister)
	r.Post("/oauth/revoke", s.handleRevoke)
}

// SessionRoutes mounts the consent API used by the web app. Mount it under /api/v1 behind auth.Authenticate (session
// cookie + CSRF for unsafe methods) and auth.RequireUser. API keys are rejected inside the handlers.
func (s *Service) SessionRoutes(r chi.Router) {
	r.Get("/oauth/authorize", httpx.Handle(s.handleConsentData))
	r.Post("/oauth/authorize/decision", httpx.Handle(s.handleDecision))
	r.Get("/oauth/grants", httpx.Handle(s.handleListGrants))
	r.Delete("/oauth/grants/{familyID}", httpx.Handle(s.handleRevokeGrant))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeOAuthError writes an RFC 6749 §5.2 error body.
func writeOAuthError(w http.ResponseWriter, status int, code, desc string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": desc})
}

// limited applies a rate-limit rule and writes 429 when exceeded. Limiter failures fail open (ratelimit contract).
func (s *Service) limited(w http.ResponseWriter, r *http.Request, rule ratelimit.Rule, key string) bool {
	if s.Limiter == nil {
		return false
	}
	res, err := s.Limiter.Allow(r.Context(), rule, key)
	if err != nil || res.Allowed {
		return false
	}
	secs := int(res.RetryAfter.Seconds()) + 1
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeOAuthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "rate limit exceeded, retry later")
	return true
}

func clientIP(r *http.Request) string { return httpx.ClientIP(r.Context()).String() }

// ASMetadata is the RFC 8414 authorization server metadata document.
func (s *Service) ASMetadata() map[string]any {
	is := s.Cfg.Issuer
	return map[string]any{
		"issuer":                                         is,
		"authorization_endpoint":                         is + "/oauth/authorize",
		"token_endpoint":                                 is + "/oauth/token",
		"registration_endpoint":                          is + "/oauth/register",
		"revocation_endpoint":                            is + "/oauth/revoke",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"client_id_metadata_document_supported":          s.Fetcher != nil,
		"authorization_response_iss_parameter_supported": true,
		"scopes_supported":                               append(append([]string{}, Scopes...), ScopeOfflineAccess),
		"service_documentation":                          is + "/docs/mcp",
	}
}

func (s *Service) handleASMetadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_ = json.NewEncoder(w).Encode(s.ASMetadata())
}

// ProtectedResourceMetadata is the RFC 9728 document for the MCP endpoint. offline_access is deliberately absent
// (MCP spec: it belongs to the authorization server metadata only).
func (s *Service) ProtectedResourceMetadata() map[string]any {
	return map[string]any{
		"resource":                 s.Cfg.Resource(),
		"authorization_servers":    []string{s.Cfg.Issuer},
		"scopes_supported":         Scopes,
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Dream Social",
	}
}

// handleToken and handleRevoke are placeholders until token.go is written (handover: see internal/oauthserver/HANDOVER
// notes in the lead's message). They answer 501 so nothing pretends to issue tokens. Delete both when token.go lands.
func (s *Service) handleToken(w http.ResponseWriter, r *http.Request) {
	if s.limited(w, r, ruleToken, r.FormValue("client_id")+"|"+clientIP(r)) {
		return
	}
	writeOAuthError(w, http.StatusNotImplemented, "temporarily_unavailable", "token endpoint not implemented yet")
}

func (s *Service) handleRevoke(w http.ResponseWriter, _ *http.Request) {
	writeOAuthError(w, http.StatusNotImplemented, "temporarily_unavailable", "revocation endpoint not implemented yet")
}

// HandleProtectedResourceMetadata serves GET /.well-known/oauth-protected-resource[/mcp]; the MCP server mounts it too.
func (s *Service) HandleProtectedResourceMetadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(s.ProtectedResourceMetadata())
}
