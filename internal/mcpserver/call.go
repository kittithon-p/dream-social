package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	confirmTTL   = 5 * time.Minute
	confirmAAD   = "mcp:confirm"
	confirmScope = "mcp-confirm"
)

// Rate limits (MCP_SPECIFICATION §8).
var (
	ruleTool    = ratelimit.Rule{Name: "mcp_tool", Max: 120, Window: time.Minute}
	ruleWrite   = ratelimit.Rule{Name: "mcp_write", Max: 30, Window: time.Minute}
	rulePublish = ratelimit.Rule{Name: "mcp_publish", Max: 10, Window: time.Hour}
	ruleUpload  = ratelimit.Rule{Name: "mcp_upload", Max: 30, Window: time.Hour}
	ruleImport  = ratelimit.Rule{Name: "mcp_import", Max: 30, Window: time.Hour}
	// ruleGenerate is per brand: it is that brand's money.
	ruleGenerate = ratelimit.Rule{Name: "mcp_generate", Max: 20, Window: time.Hour}
)

// writeTimeout bounds a change that keeps running after its client disconnected.
const writeTimeout = 30 * time.Second

// previewed is what a dry_run looked at.
type previewed struct {
	// Data is shown to the user.
	Data any
	// State is what the confirmation token is bound to.
	State string
	// ContentHash is the version the preview showed, for tools that act on exactly that content.
	ContentHash string
	// VersionID is that version of a post.
	VersionID string
}

type (
	verifiedHashKey    struct{}
	verifiedVersionKey struct{}
)

// verifiedHash is the content hash of the preview that the confirmation token was checked against.
func verifiedHash(ctx context.Context) string {
	h, _ := ctx.Value(verifiedHashKey{}).(string)
	return h
}

// verifiedVersion is the version of the post in that preview.
func verifiedVersion(ctx context.Context) string {
	id, _ := ctx.Value(verifiedVersionKey{}).(string)
	return id
}

// Argument pieces shared by tools. The pipeline reads and clears them through the methods.
type (
	wsArgs struct {
		WorkspaceID string `json:"workspace_id" jsonschema:"workspace id from list_workspaces"`
	}
	idemArgs struct {
		IdempotencyKey string `json:"idempotency_key,omitempty" jsonschema:"required unless dry_run: a new random string (8-128 characters) per intent; reuse it only to retry the same call"`
	}
	confirmArgs struct {
		DryRun            bool   `json:"dry_run,omitempty" jsonschema:"preview without changing anything; returns a confirmation_token"`
		ConfirmationToken string `json:"confirmation_token,omitempty" jsonschema:"token from the dry_run of the same arguments"`
	}
)

func (a *wsArgs) workspace() string          { return a.WorkspaceID }
func (a *idemArgs) idempotency() *string     { return &a.IdempotencyKey }
func (a *confirmArgs) confirm() *confirmArgs { return a }

type (
	workspaceArg interface{ workspace() string }
	idemArg      interface{ idempotency() *string }
	confirmArg   interface{ confirm() *confirmArgs }
)

// spec describes one tool.
type spec struct {
	name, title, desc string
	scope, perm       string
	// also lists further scopes the tool cannot work without, such as social:read for tools that preview a post.
	also        []string
	readOnly    bool
	destructive bool
	idempotent  bool
	openWorld   bool
	// timeout replaces writeTimeout for tools that wait for a slow service.
	timeout time.Duration
}

// tool is a spec plus its behaviour.
type tool[In any] struct {
	spec
	run func(context.Context, *oauthserver.Grant, In) (Result, error)
	// preview answers dry_run: it checks what it can without changing anything.
	preview func(context.Context, *oauthserver.Grant, In) (previewed, error)
	// needsToken reports whether these arguments require a confirmation token.
	needsToken func(context.Context, *oauthserver.Grant, In) bool
}

func always[In any](context.Context, *oauthserver.Grant, In) bool { return true }

func register[In any](s *Server, t tool[In]) {
	no := false
	ann := &mcp.ToolAnnotations{Title: t.title, ReadOnlyHint: t.readOnly, DestructiveHint: &t.destructive, IdempotentHint: t.idempotent || t.readOnly,
		OpenWorldHint: &t.openWorld}
	if t.readOnly {
		ann.DestructiveHint = &no
	}
	s.scopes[t.name] = append([]string{t.scope}, t.also...)
	mcp.AddTool(s.mcp, &mcp.Tool{Name: t.name, Title: t.title, Description: t.desc, Annotations: ann},
		func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Result, error) {
			res, err := dispatch(ctx, s, t, grantOf(req), in)
			if err != nil {
				s.auditRefusal(ctx, grantOf(req), t.name, err, postIDOf(in))
				return errorResult(ctx, t.name, err), Result{}, nil
			}
			return nil, res, nil
		})
}

func grantOf(req *mcp.CallToolRequest) *oauthserver.Grant {
	if req == nil || req.Extra == nil || req.Extra.TokenInfo == nil {
		return nil
	}
	g, _ := req.Extra.TokenInfo.Extra[grantKey].(*oauthserver.Grant)
	return g
}

// dispatch is the order every call follows: scope and permission, workspace, then for changes: idempotency replay,
// confirmation token, nonce, execution. A replay is answered before the token is looked at, so a client that lost a
// response can retry with the same key and token.
func dispatch[In any](ctx context.Context, s *Server, t tool[In], g *oauthserver.Grant, in In) (Result, error) {
	var none Result
	if g == nil {
		return none, errTool("unauthenticated", "sign in again")
	}
	for _, sc := range s.scopes[t.name] {
		if !g.HasScope(sc) {
			return none, errTool("insufficient_scope", "this tool needs the scope "+sc)
		}
	}
	if t.perm != "" && !g.Access.Has(t.perm) {
		return none, &toolError{Code: "forbidden", Message: "you do not have permission for this action", Details: map[string]string{"required_permission": t.perm}}
	}
	if err := s.limit(ctx, ruleTool, g.FamilyID.String()); err != nil {
		return none, err
	}
	// Here, not in the HTTP layer: every tool call passes, however its message was written.
	if err := s.cfg.Plans.APICall(ctx, store.New(s.cfg.Pool), g.WorkspaceID); err != nil {
		var he *httpx.Error
		if errors.As(err, &he) {
			return none, errTool(he.Code, he.Message)
		}
		return none, err
	}
	if w, ok := any(&in).(workspaceArg); ok {
		if id, err := uuid.Parse(w.workspace()); err != nil || id != g.WorkspaceID {
			return none, errNotFound
		}
	}
	if t.readOnly {
		return t.run(ctx, g, in)
	}

	var key, token string
	var dry bool
	if c, ok := any(&in).(confirmArg); ok {
		dry, token = c.confirm().DryRun, c.confirm().ConfirmationToken
		*c.confirm() = confirmArgs{}
	}
	if i, ok := any(&in).(idemArg); ok {
		key = *i.idempotency()
		*i.idempotency() = ""
	}
	// What is left of the arguments is the intent: it identifies a replay and binds a confirmation.
	raw, err := json.Marshal(in)
	if err != nil {
		return none, err
	}
	sum := sha256.Sum256(append([]byte(t.name+"\n"), raw...))

	if dry {
		if t.preview == nil {
			return none, errTool("dry_run_not_supported", "this tool has no dry_run")
		}
		p, err := t.preview(ctx, g, in)
		if err != nil {
			return none, err
		}
		return s.dryRun(ctx, g, t.name, sum[:], p, t.needsToken != nil, postIDOf(in))
	}
	if len(key) < 8 || len(key) > 128 {
		return none, errTool("validation_failed", "idempotency_key is required (8-128 characters, a new one per intent)")
	}

	// From here a disconnecting client must not look like a failed change.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), max(t.timeout, writeTimeout))
	defer cancel()
	q := store.New(s.cfg.Pool)
	client := sha256.Sum256([]byte(g.ClientID)) // client ids can be 2 KiB URLs, too long for the unique index
	scope := "mcp:" + hex.EncodeToString(client[:16]) + ":" + g.UserID.String() + ":" + g.WorkspaceID.String()
	row, err := q.InsertIdempotencyKey(ctx, store.InsertIdempotencyKeyParams{Scope: scope, Key: t.name + ":" + key, Method: "MCP", Path: t.name,
		RequestHash: sum[:], ExpiresAt: s.now().Add(idempotency.TTL)})
	if db.IsNotFound(err) {
		return s.replay(ctx, q, scope, t.name+":"+key, sum[:])
	}
	if err != nil {
		return none, err
	}
	release := func() {
		// Not ctx: the key must be released even when the call ran out of time.
		if err := q.DeleteIdempotencyKey(context.WithoutCancel(ctx), row.ID); err != nil {
			slog.WarnContext(ctx, "mcp idempotency key not released", "error", err)
		}
	}
	done := false
	defer func() {
		if !done {
			release()
		}
	}()

	// Limits are checked after the replay, so retries are free, and before the nonce is used up.
	if err := s.limitChange(ctx, g, t.name); err != nil {
		return none, err
	}
	if t.needsToken != nil && t.needsToken(ctx, g, in) {
		var seen previewed
		if err := s.consume(ctx, g, t.name, sum[:], token, func() (string, error) {
			var err error
			if t.preview != nil {
				seen, err = t.preview(ctx, g, in)
			}
			return seen.State, err
		}); err != nil {
			return none, err
		}
		ctx = context.WithValue(context.WithValue(ctx, verifiedHashKey{}, seen.ContentHash), verifiedVersionKey{}, seen.VersionID)
	}
	res, err := t.run(ctx, g, in)
	if err != nil {
		return none, err
	}
	done = true
	// The change is committed: record it even if the client has gone away.
	status, body := int32(200), []byte(nil)
	sensitive := res.Data != nil && isSensitive(res.Data)
	if !sensitive {
		if body, err = json.Marshal(res); err != nil {
			return res, nil
		}
	}
	headers, _ := json.Marshal(map[string]bool{"sensitive": sensitive})
	if err := q.CompleteIdempotencyKey(ctx, store.CompleteIdempotencyKeyParams{ID: row.ID, StatusCode: &status,
		ResponseBody: body, ResponseHeaders: headers}); err != nil {
		slog.WarnContext(ctx, "mcp idempotency result not stored", "error", err)
	}
	return res, nil
}

// secret marks result data that must never be stored, such as a presigned upload URL.
type secret struct{ json.RawMessage }

func isSensitive(v any) bool { _, ok := v.(secret); return ok }

func (s *Server) replay(ctx context.Context, q *store.Queries, scope, key string, hash []byte) (Result, error) {
	var none Result
	row, err := q.GetIdempotencyKey(ctx, store.GetIdempotencyKeyParams{Scope: scope, Key: key})
	if err != nil {
		return none, err
	}
	switch {
	case !security.EqualConstantTime(row.RequestHash, hash):
		return none, errTool("idempotency_key_reused", "this idempotency_key was already used with different arguments")
	case row.State != "completed":
		return none, errTool("idempotency_in_progress", "a call with this idempotency_key is still running; check with get_post")
	case len(row.ResponseBody) == 0:
		return none, errTool("idempotency_secret_not_replayable", "this call already succeeded; its one-time upload URL cannot be shown again")
	}
	var res Result
	if err := json.Unmarshal(row.ResponseBody, &res); err != nil {
		return none, err
	}
	res.Meta.IdempotentReplay = true
	return res, nil
}

func (s *Server) limit(ctx context.Context, rule ratelimit.Rule, key string) error {
	if s.cfg.Limiter == nil {
		return nil
	}
	res, err := s.cfg.Limiter.Allow(ctx, rule, key)
	if err != nil || res.Allowed { // fail open (ratelimit contract)
		return nil
	}
	secs := int(res.RetryAfter.Seconds()) + 1
	return &toolError{Code: "rate_limited", Message: fmt.Sprintf("too many calls, retry in %d seconds", secs),
		Details: map[string]int{"retry_after_seconds": secs}}
}

func (s *Server) limitChange(ctx context.Context, g *oauthserver.Grant, tool string) error {
	if err := s.limit(ctx, ruleWrite, g.FamilyID.String()); err != nil {
		return err
	}
	switch tool {
	case "publish_post", "retry_failed_post":
		return s.limit(ctx, rulePublish, g.UserID.String()+":"+g.WorkspaceID.String())
	case "upload_media":
		return s.limit(ctx, ruleUpload, g.FamilyID.String())
	case "import_article":
		return s.limit(ctx, ruleImport, g.FamilyID.String())
	}
	return nil
}

// confirmation is the sealed content of a confirmation token. Binding is a digest of the user, client, workspace, tool,
// arguments and previewed state, which keeps the token short enough for a model to copy. The token proves that these
// arguments were previewed against this state by this client; it does not prove that a person agreed.
type confirmation struct {
	Binding []byte `json:"b"`
	Expires int64  `json:"e"`
	Nonce   string `json:"n"`
}

func binding(g *oauthserver.Grant, tool string, args []byte, state string) []byte {
	raw, _ := json.Marshal([]any{g.UserID, g.ClientID, g.WorkspaceID, tool, args, state})
	sum := sha256.Sum256(raw)
	return sum[:]
}

func (s *Server) dryRun(ctx context.Context, g *oauthserver.Grant, name string, args []byte, p previewed, confirmable bool, postID string) (Result, error) {
	res := Result{Data: p.Data, Meta: Meta{DryRun: true}}
	if confirmable {
		exp := s.now().Add(confirmTTL)
		raw, err := json.Marshal(confirmation{Binding: binding(g, name, args, p.State), Expires: exp.Unix(), Nonce: security.RandomToken(18)})
		if err != nil {
			return Result{}, err
		}
		if res.Meta.ConfirmationToken, err = s.cfg.Keys.Encrypt(raw, confirmAAD); err != nil {
			return Result{}, err
		}
		res.Meta.ConfirmationExpiresAt = exp.UTC().Format(time.RFC3339)
	}
	s.auditDryRun(ctx, g, name, postID)
	return res, nil
}

var errMismatch = errTool("confirmation_mismatch", "the confirmation_token does not match this call or the content changed since the preview; run dry_run again")

// consume verifies a confirmation token and uses up its nonce atomically.
func (s *Server) consume(ctx context.Context, g *oauthserver.Grant, name string, args []byte, token string, state func() (string, error)) error {
	if token == "" {
		return errTool("confirmation_required", "call "+name+" with dry_run=true first, show the user the result, then call again with its confirmation_token")
	}
	raw, err := s.cfg.Keys.Decrypt(token, confirmAAD)
	if err != nil {
		return errMismatch
	}
	var c confirmation
	if err := json.Unmarshal(raw, &c); err != nil {
		return errMismatch
	}
	if s.now().Unix() >= c.Expires {
		return errTool("confirmation_expired", "the confirmation_token expired; run dry_run again")
	}
	current, err := state()
	if err != nil {
		return err
	}
	if !security.EqualConstantTime(c.Binding, binding(g, name, args, current)) {
		return errMismatch
	}
	// The row outlives the token, so cleanup cannot make a token usable again.
	_, err = store.New(s.cfg.Pool).InsertIdempotencyKey(ctx, store.InsertIdempotencyKeyParams{Scope: confirmScope, Key: c.Nonce, Method: "MCP",
		Path: name, RequestHash: args, ExpiresAt: time.Unix(c.Expires, 0).Add(time.Hour)})
	if db.IsNotFound(err) {
		return errTool("confirmation_used", "the confirmation_token was already used; run dry_run again")
	}
	return err
}

func detailText(d any) string {
	if d == nil {
		return ""
	}
	raw, err := json.Marshal(d)
	if err != nil || errors.Is(err, context.Canceled) {
		return ""
	}
	return " " + string(raw)
}
