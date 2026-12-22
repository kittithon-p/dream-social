package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Changes are audited by the REST handlers the tools call. This file records what never reaches them: previews and
// refusals. No token, code or argument text is recorded.

// ruleRejectAudit keeps a flood of bad tokens from filling the audit log.
var ruleRejectAudit = ratelimit.Rule{Name: "mcp_reject_audit", Max: 10, Window: time.Minute}

// postIDOf returns the post a tool's arguments name, or "".
func postIDOf(in any) string {
	raw, err := json.Marshal(in)
	if err != nil {
		return ""
	}
	var v struct {
		PostID string `json:"post_id"`
	}
	_ = json.Unmarshal(raw, &v)
	id, err := uuid.Parse(v.PostID)
	if err != nil {
		return ""
	}
	return id.String()
}

func (s *Server) record(ctx context.Context, g *oauthserver.Grant, userAgent string, e audit.Entry) {
	ctx = context.WithoutCancel(ctx)
	if g != nil {
		ctx = identity.WithPrincipal(ctx, &identity.Principal{Kind: identity.KindMCP, UserID: g.UserID, MCPClientID: g.ClientID, IsAIAgent: true})
		ws := g.WorkspaceID
		e.WorkspaceID = &ws
		userAgent = "mcp:" + g.ClientName
	}
	if err := audit.Record(ctx, store.New(s.cfg.Pool), userAgent, e); err != nil {
		slog.WarnContext(ctx, "mcp audit entry not written", "action", e.Action, "error", err)
	}
}

func toolEntry(action, tool, postID string, meta map[string]any) audit.Entry {
	e := audit.Entry{Action: action, TargetType: "mcp_tool", TargetID: tool, Metadata: meta}
	if postID != "" {
		e.TargetType, e.TargetID = "post", postID
		meta["tool"] = tool
	}
	return e
}

func (s *Server) auditDryRun(ctx context.Context, g *oauthserver.Grant, tool, postID string) {
	s.record(ctx, g, "", toolEntry("mcp."+tool+".dry_run", tool, postID, map[string]any{}))
}

// auditRefusal records a tool call that was refused or failed.
func (s *Server) auditRefusal(ctx context.Context, g *oauthserver.Grant, tool string, err error, postID string) {
	if g == nil {
		return
	}
	code := "internal_error"
	var (
		te *toolError
		se *serverError
	)
	switch {
	case errors.As(err, &se):
		code = se.Code
	case errors.As(err, &te):
		code = te.Code
	}
	s.record(ctx, g, "", toolEntry("mcp."+tool, tool, postID, map[string]any{"is_error": true, "error_code": code}))
}

// auditRejection records an HTTP request refused before it reached a tool.
func (s *Server) auditRejection(r *http.Request, g *oauthserver.Grant, action, reason string) {
	if s.limit(r.Context(), ruleRejectAudit, httpx.ClientIP(r.Context()).String()) != nil {
		return
	}
	s.record(r.Context(), g, r.UserAgent(), audit.Entry{Action: action, TargetType: "mcp", TargetID: "endpoint", Metadata: map[string]any{"reason": reason}})
}
