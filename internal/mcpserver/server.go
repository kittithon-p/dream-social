// Package mcpserver is the Model Context Protocol server of Dream Social: stateless Streamable HTTP, protected by the
// OAuth access tokens of internal/oauthserver. See README.md.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	grantKey       = "grant"
	maxRequestBody = 1 << 20

	instructions = "Dream Social manages scheduled social posts per brand. A local time without a timezone is in the brand's time zone. " +
		"Always pass workspace_id and brand_id, use a new idempotency_key per intent, call dry_run before publish, cancel, pause " +
		"or approve, and never invent facts such as dates, quotas or fees. A confirmation_token only proves that the action was " +
		"previewed, not that a person agreed: show the preview to the user and wait for their answer."
)

// Config wires the server.
type Config struct {
	Pool *pgxpool.Pool
	// OAuth verifies access tokens and serves the protected resource metadata.
	OAuth *oauthserver.Service
	// Keys seals confirmation tokens.
	Keys *security.Keyring
	// Slots answers free-slot questions (publishing.Engine.Scheduling()); nil makes those tools not available.
	Slots *scheduling.Service
	// AI estimates the cost of generate_social_posts for its dry run; nil makes that tool not available.
	AI *ai.Service
	// Integrations tells import_article what an import would do; nil makes that tool not available.
	Integrations *integrations.Service
	// Mounts are the workspace route sets the tools call: posts, approval, media and social accounts.
	Mounts  []Routes
	Limiter ratelimit.Limiter // nil disables rate limiting
	// AllowedOrigins are the browser origins accepted besides the issuer's. Requests without Origin are accepted.
	// Plans counts tool calls against the plan of the workspace; nil on a normal installation.
	Plans          *plans.Guard
	AllowedOrigins []string
	Version        string
	Now            func() time.Time
}

// Server serves MCP.
type Server struct {
	cfg    Config
	mcp    *mcp.Server
	bridge http.Handler
	scopes map[string][]string // tool name -> required scopes
}

// New builds the server and registers every tool.
func New(cfg Config) *Server {
	s := &Server{cfg: cfg, bridge: newBridge(cfg.Mounts), scopes: map[string][]string{}}
	s.mcp = mcp.NewServer(&mcp.Implementation{Name: "dream-social", Title: "Dream Social", Version: cfg.Version},
		&mcp.ServerOptions{Instructions: instructions})
	s.registerTools()
	return s
}

func (s *Server) now() time.Time {
	if s.cfg.Now != nil {
		return s.cfg.Now()
	}
	return time.Now()
}

// Handler serves POST /mcp and the RFC 9728 metadata. The caller adds request context, logging and recovery.
func (s *Server) Handler() http.Handler {
	transport := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	// The token was verified by authenticate; this only hands the result to the SDK, without a second database read.
	verified := auth.RequireBearerToken(func(ctx context.Context, _ string, _ *http.Request) (*auth.TokenInfo, error) {
		g, ok := ctx.Value(grantCtxKey{}).(*oauthserver.Grant)
		if !ok {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{UserID: g.UserID.String(), Scopes: g.Scopes, Expiration: g.ExpiresAt, Extra: map[string]any{grantKey: g}}, nil
	}, &auth.RequireBearerTokenOptions{ResourceMetadataURL: s.cfg.OAuth.Cfg.ResourceMetadataURL()})(transport)

	mux := http.NewServeMux()
	mux.Handle(oauthserver.MCPPath, s.checkOrigin(s.authenticate(s.stepUp(verified))))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.cfg.OAuth.HandleProtectedResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource"+oauthserver.MCPPath, s.cfg.OAuth.HandleProtectedResourceMetadata)
	return mux
}

type grantCtxKey struct{}

func (s *Server) checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != s.cfg.OAuth.Cfg.Issuer && !slices.Contains(s.cfg.AllowedOrigins, o) {
			s.auditRejection(r, nil, "mcp.auth_rejected", "origin_not_allowed")
			httpError(w, http.StatusForbidden, "origin_not_allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func httpError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func (s *Server) challenge(extra string) string {
	return "Bearer " + extra + `resource_metadata="` + s.cfg.OAuth.Cfg.ResourceMetadataURL() + `"`
}

// authenticate answers 401 for a bad token and 503 when it cannot be checked: a database outage must not make every
// client start a new sign-in.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		var (
			g   *oauthserver.Grant
			err = oauthserver.ErrInvalidToken
		)
		if strings.EqualFold(scheme, "Bearer") {
			g, err = s.cfg.OAuth.VerifyAccessToken(r.Context(), strings.TrimSpace(token))
		}
		switch {
		case errors.Is(err, oauthserver.ErrInvalidToken):
			extra := ""
			if token != "" {
				extra = `error="invalid_token", `
				// A request without any token is the normal start of sign-in and is not recorded.
				s.auditRejection(r, nil, "mcp.auth_rejected", "invalid_token")
			}
			w.Header().Set("WWW-Authenticate", s.challenge(extra+`scope="`+strings.Join(oauthserver.DefaultScopes, " ")+`", `))
			httpError(w, http.StatusUnauthorized, "unauthorized")
		case err != nil:
			slog.ErrorContext(r.Context(), "mcp token verification failed", "error", err)
			w.Header().Set("Retry-After", "5")
			httpError(w, http.StatusServiceUnavailable, "temporarily_unavailable")
		default:
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), grantCtxKey{}, g)))
		}
	})
}

// stepUp caps the body and answers 403 insufficient_scope for a tool call the token cannot make, so the client can ask
// the user for more scopes. It is only a hint: every tool checks the scope again on the grant.
func (s *Server) stepUp(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBody))
		if err != nil {
			httpError(w, http.StatusRequestEntityTooLarge, "body_too_large")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var msg struct {
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		g, _ := r.Context().Value(grantCtxKey{}).(*oauthserver.Grant)
		if json.Unmarshal(body, &msg) == nil && msg.Method == "tools/call" && g != nil {
			missing := slices.DeleteFunc(slices.Clone(s.scopes[msg.Params.Name]), g.HasScope)
			if len(missing) > 0 {
				want := append(slices.Clone(g.Scopes), missing...)
				s.auditRejection(r, g, "mcp.scope_stepup", msg.Params.Name)
				w.Header().Set("WWW-Authenticate", s.challenge(`error="insufficient_scope", scope="`+strings.Join(want, " ")+`", `))
				httpError(w, http.StatusForbidden, "insufficient_scope")
				return
			}
		}
		if msg.Method == "tools/call" && g != nil {
			if err := s.cfg.Plans.APICall(r.Context(), store.New(s.cfg.Pool), g.WorkspaceID); err != nil {
				var he *httpx.Error
				if !errors.As(err, &he) {
					slog.ErrorContext(r.Context(), "mcp plan check failed", "error", err)
					httpError(w, http.StatusServiceUnavailable, "temporarily_unavailable")
					return
				}
				httpError(w, he.Status, he.Code)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
