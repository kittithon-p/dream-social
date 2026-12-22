package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"

	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
)

// The bridge runs the REST handlers in process, so a tool call passes the same validation, permission checks, brand
// isolation, transaction and audit code as the dashboard. workspace.Resolve is not mounted: the principal and the
// access come from the OAuth grant, already narrowed to its brands and scopes.

// Routes mounts one module's workspace-scoped routes (posts.Service.Routes, media.Service.Routes ...).
type Routes func(chi.Router)

const (
	bridgePrefix = "/workspaces/{workspaceID}"
	// maxResponse keeps a tool result within what MCP clients accept.
	maxResponse = 512 << 10
	// sensitiveHeader is set by idempotency.MarkSensitive on responses that carry a one-time secret.
	sensitiveHeader = "X-Ds-Sensitive-Response"
)

func newBridge(mounts []Routes) http.Handler {
	r := chi.NewRouter()
	r.Route(bridgePrefix, func(r chi.Router) {
		for _, m := range mounts {
			m(r)
		}
	})
	return r
}

type recorder struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
}

func (r *recorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	if r.body.Len()+len(b) > maxResponse {
		r.overflow = true
		return len(b), nil
	}
	return r.body.Write(b)
}

// response is a successful REST response.
type response struct {
	Data       json.RawMessage
	NextCursor *string
	Sensitive  bool
}

// invoke calls one workspace route as the grant's user. path is built by the tool from constants and parsed UUIDs only.
func (s *Server) invoke(ctx context.Context, g *oauthserver.Grant, method, path string, query url.Values, body any) (res response, err error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return res, err
		}
	}
	// A nil route context makes chi start a new one instead of treating this as a sub-router of the MCP request.
	ctx = context.WithValue(ctx, chi.RouteCtxKey, (*chi.Context)(nil))
	ctx = identity.WithPrincipal(ctx, &identity.Principal{Kind: identity.KindMCP, UserID: g.UserID, MCPClientID: g.ClientID,
		IsAIAgent: true, Locale: locales.Default})
	ctx = identity.WithAccess(ctx, g.Access)
	u := url.URL{Path: "/workspaces/" + g.WorkspaceID.String() + path, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), &buf)
	if err != nil {
		return res, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "mcp:"+g.ClientName)
	rec := &recorder{header: http.Header{}}
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "mcp bridge panic", "panic", p, "stack", string(debug.Stack()))
			err = errors.New("mcpserver: handler panicked")
		}
	}()
	s.bridge.ServeHTTP(rec, req)
	if rec.overflow {
		if method != http.MethodGet && rec.status >= 200 && rec.status < 300 {
			return res, nil // the change is made: reporting a failure would make the client repeat it
		}
		return res, &toolError{Code: "result_too_large", Message: "the result is too large: narrow the filters or lower limit"}
	}
	res.Sensitive = rec.header.Get(sensitiveHeader) != ""
	var env struct {
		Data       json.RawMessage `json:"data"`
		NextCursor *string         `json:"next_cursor"`
		Error      *toolError      `json:"error"`
	}
	if rec.body.Len() > 0 {
		if err := json.Unmarshal(rec.body.Bytes(), &env); err != nil {
			return res, err
		}
	}
	switch {
	case rec.status >= 500:
		// Handler messages for server errors are generic already, but the code tells a client what is missing.
		if env.Error != nil {
			return res, &serverError{*env.Error}
		}
		return res, errors.New("mcpserver: handler failed")
	case rec.status >= 400:
		if env.Error == nil {
			return res, errors.New("mcpserver: handler refused without an error body")
		}
		return res, env.Error
	}
	res.Data, res.NextCursor = env.Data, env.NextCursor
	return res, nil
}
