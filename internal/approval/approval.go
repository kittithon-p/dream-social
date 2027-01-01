// Package approval implements the approval workflow (master prompt §6.9): submit, approve (multi-level, each level by
// a different person), reject, request changes, comment and revoke, with an immutable history. Approval binds to one
// post version and its content hash: any new version supersedes open requests and clears the approval.
package approval

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/events"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Canceller cancels scheduled publishing of targets (implemented by the publishing engine).
type Canceller interface {
	CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, reason string) error
}

// Service holds the approval dependencies. Notifier and Engine are optional.
type Service struct {
	Pool     *pgxpool.Pool
	Notifier *notify.Notifier
	Engine   Canceller
	now      func() time.Time
}

// New builds the service.
func New(pool *pgxpool.Pool, notifier *notify.Notifier, engine Canceller) *Service {
	return &Service{Pool: pool, Notifier: notifier, Engine: engine, now: time.Now}
}

// Routes mounts the workspace-scoped approval routes (flat routes: they share /posts/{postID} with internal/posts).
func (s *Service) Routes(r chi.Router) {
	r.With(workspace.Require(rbac.PermPostsRead)).Get("/approvals", httpx.Handle(s.handlePending))
	r.With(workspace.Require(rbac.PermPostsRead)).Get("/posts/{postID}/approvals", httpx.Handle(s.handleHistory))
	r.With(workspace.Require(rbac.PermPostsDraft)).Post("/posts/{postID}/submit", httpx.Handle(s.handleSubmit))
	r.With(workspace.Require(rbac.PermPostsApprove)).Post("/posts/{postID}/approve", httpx.Handle(s.decision(actionApprove)))
	r.With(workspace.Require(rbac.PermPostsApprove)).Post("/posts/{postID}/reject", httpx.Handle(s.decision(actionReject)))
	r.With(workspace.Require(rbac.PermPostsApprove)).Post("/posts/{postID}/request-changes", httpx.Handle(s.decision(actionChanges)))
	r.With(workspace.Require(rbac.PermPostsApprove)).Post("/posts/{postID}/revoke", httpx.Handle(s.handleRevoke))
	r.With(workspace.Require(rbac.PermPostsRead)).Post("/posts/{postID}/comments", httpx.Handle(s.handleComment))
}

// Policy is the brand approval policy (same JSON as workspace.ApprovalPolicy).
type Policy = workspace.ApprovalPolicy

// Actor is who performs an approval action.
type Actor struct {
	Type     string // user | api_key | mcp_oauth
	UserID   *uuid.UUID
	APIKeyID *uuid.UUID
	IsAI     bool
	Via      string // web | api | mcp | automation
	// Person is the human behind the action: the user, or the creator of the API key. "Submitter cannot approve" rules
	// compare people, so a user cannot approve through the web what their own API key submitted.
	Person *uuid.UUID
}

// ActorFrom derives the actor from the request principal.
func ActorFrom(ctx context.Context) Actor {
	p := identity.PrincipalFrom(ctx)
	if p == nil {
		return Actor{Type: "system", Via: "automation"}
	}
	if p.IsAPIKey() {
		k, u := p.APIKeyID, p.UserID
		return Actor{Type: "api_key", APIKeyID: &k, IsAI: p.IsAIAgent, Via: "api", Person: &u}
	}
	u := p.UserID
	if p.IsMCP() {
		return Actor{Type: "mcp_oauth", UserID: &u, IsAI: true, Via: "mcp", Person: &u}
	}
	return Actor{Type: "user", UserID: &u, Via: "web", Person: &u}
}

// same reports whether the actor is the principal recorded as (userID, keyID): the same API key, or the same person.
func (a Actor) same(userID, keyID *uuid.UUID) bool {
	if a.APIKeyID != nil && keyID != nil && *keyID == *a.APIKeyID {
		return true
	}
	return a.Person != nil && userID != nil && *userID == *a.Person
}

// PolicyFor reads the brand's policy with defaults.
func PolicyFor(b store.Brand) Policy {
	p := workspace.DefaultApprovalPolicy()
	_ = json.Unmarshal(b.ApprovalPolicy, &p)
	return p
}

// Risk classifies content for risk-based approval. High risk: expires within 48 hours, a reel/short, or a link to a
// domain that is not one of the brand's websites.
func Risk(c compose.Content, websites []string, now time.Time) (string, []string) {
	var reasons []string
	if c.ExpiresAt != nil && c.ExpiresAt.Before(now.Add(48*time.Hour)) {
		reasons = append(reasons, "expires_within_48h")
	}
	reel := c.ContentKind == "reel"
	for _, t := range c.Targets {
		reel = reel || t.Format == "reel" || t.Format == "short"
	}
	if reel {
		reasons = append(reasons, "reel")
	}
	if c.LinkURL != "" && !ownDomain(c.LinkURL, websites) {
		reasons = append(reasons, "external_link")
	}
	switch {
	case len(reasons) > 0:
		return "high", reasons
	case c.LinkURL == "":
		return "low", []string{}
	}
	return "normal", []string{}
}

func ownDomain(link string, websites []string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	for _, w := range websites {
		wu, err := url.Parse(w)
		if err != nil {
			continue
		}
		wh := strings.TrimPrefix(strings.ToLower(wu.Hostname()), "www.")
		if wh != "" && (host == wh || strings.HasSuffix(host, "."+wh)) {
			return true
		}
	}
	return false
}

// Result describes the outcome of a submission.
type Result struct {
	Request      store.ApprovalRequest
	AutoApproved bool
	RiskLevel    string
	RiskReasons  []string
}

var submittable = []string{"DRAFT", "REJECTED", "FAILED", "CANCELLED", "EXPIRED"}

// assessment is what the policy of the brand says about one version.
type assessment struct {
	policy  Policy
	level   string
	reasons []string
	auto    bool
}

func (s *Service) assess(ctx context.Context, q *store.Queries, post store.Post, c compose.Content, actor Actor) (assessment, error) {
	brand, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: post.WorkspaceID, ID: post.BrandID})
	if err != nil {
		return assessment{}, err
	}
	if brand.Status != "active" {
		return assessment{}, httpx.Coded(http.StatusConflict, "brand_inactive", nil)
	}
	sites, err := q.ListWebsites(ctx, store.ListWebsitesParams{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID})
	if err != nil {
		return assessment{}, err
	}
	urls := make([]string, 0, len(sites))
	for _, w := range sites {
		urls = append(urls, w.Url)
	}
	out := assessment{policy: PolicyFor(brand)}
	out.level, out.reasons = Risk(c, urls, s.now())
	out.auto = out.policy.Mode == "automatic" || (out.policy.Mode == "risk_based" && out.level != "high")
	if out.auto && actor.IsAI && !out.policy.AllowAISelfApproval {
		out.auto = false
	}
	return out, nil
}

// open writes the approval request of a version.
func (s *Service) open(ctx context.Context, q *store.Queries, post store.Post, v store.PostVersion, a assessment, levels int, actor Actor) (store.ApprovalRequest, error) {
	snap, _ := json.Marshal(map[string]any{"mode": a.policy.Mode, "levels": a.policy.Levels, "require_different_approver": a.policy.RequireDifferentApprover,
		"allow_ai_self_approval": a.policy.AllowAISelfApproval, "via_api_key": a.policy.ViaAPIKey, "risk_level": a.level, "risk_reasons": a.reasons, "auto_approved": a.auto})
	arg := store.CreateApprovalRequestParams{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, PostVersionID: v.ID, ContentHash: v.ContentHash,
		PolicySnapshot: snap, RiskLevel: a.level, LevelsRequired: int16(levels), SubmittedByType: actor.Type, SubmittedByUserID: actor.Person, //nolint:gosec // G115: 0-5
		SubmittedByApiKeyID: actor.APIKeyID}
	return q.CreateApprovalRequest(ctx, arg)
}

// SubmitVersion creates the approval request for the post's current version (the post row must be locked by the
// caller's transaction). Automatic policies and low-risk content under risk_based approve immediately, except for
// AI-agent submissions unless the policy allows AI self-approval. Where the brand waits for a person for what an ordinary
// API key sends (KeysWaitForAPerson), such a key's submission or edit gets a review in every mode. Elsewhere text an AI
// wrote is treated like a person's, and a key that may publish has it approved at once when its request names what it
// submits (ADR-023).
func (s *Service) SubmitVersion(ctx context.Context, q *store.Queries, post store.Post, v store.PostVersion, c compose.Content, actor Actor, comment string, opts ...SubmitOption) (Result, error) {
	var so submitOptions
	for _, o := range opts {
		o(&so)
	}
	atOnce := false
	byKey := actor.APIKeyID != nil && !actor.IsAI
	byAI := actor.IsAI && (actor.Type == "api_key" || actor.Type == "mcp_oauth") // an AI agent's key or an MCP client
	if byKey || byAI {
		wait, err := KeysWaitForAPerson(ctx, q, post.WorkspaceID, post.BrandID)
		if err != nil {
			return Result{}, err
		}
		switch {
		case wait && byKey:
			so.forceReview = true
		case wait:
			// Submitting what an ordinary key sent does not let an AI release it where the mode would approve it.
			sent, err := q.PostSentByOrdinaryKey(ctx, store.PostSentByOrdinaryKeyParams{WorkspaceID: post.WorkspaceID, PostID: post.ID})
			if err != nil {
				return Result{}, err
			}
			so.forceReview = so.forceReview || sent
		case byKey && actor.Type == "api_key" && so.namesVersion:
			// Submitting is all a key that may publish would need to do: no review holds what it could publish.
			touched, err := q.PostTouchedByAI(ctx, store.PostTouchedByAIParams{WorkspaceID: post.WorkspaceID, PostID: post.ID})
			if err != nil {
				return Result{}, err
			}
			if touched {
				if atOnce, err = MayPublishDirectly(ctx, q, post); err != nil {
					return Result{}, err
				}
			}
		}
	}
	a, err := s.assess(ctx, q, post, c, actor)
	if err != nil {
		return Result{}, err
	}
	a.auto = a.auto || atOnce
	if so.forceReview {
		a.auto = false
	}
	if so.onlyAutomatic && !a.auto {
		return Result{}, nil
	}
	if _, err := s.Supersede(ctx, q, post, "resubmitted"); err != nil {
		return Result{}, err
	}
	levels := max(1, a.policy.Levels)
	if a.auto {
		levels = 0
	}
	req, err := s.open(ctx, q, post, v, a, levels, actor)
	if err != nil {
		return Result{}, err
	}
	if err := s.history(ctx, q, req, 1, "submitted", comment, actor); err != nil {
		return Result{}, err
	}
	res := Result{Request: req, AutoApproved: a.auto, RiskLevel: a.level, RiskReasons: a.reasons}
	if a.auto {
		if err := s.history(ctx, q, req, 1, "auto_approved", "", Actor{Type: "system", Via: "automation"}); err != nil {
			return res, err
		}
		if err := q.UpdateApprovalRequest(ctx, store.UpdateApprovalRequestParams{Status: "approved", LevelsApproved: 0, ID: req.ID}); err != nil {
			return res, err
		}
		res.Request.Status = "approved"
		if err := s.markApproved(ctx, q, post, v.ID); err != nil {
			return res, err
		}
		announce(ctx, q, post, events.ApprovalDecided, "APPROVED", "auto_approved")
		return res, nil
	}
	if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: "PENDING_REVIEW", ClearApproval: true, ID: post.ID}); err != nil {
		return res, err
	}
	if err := q.SetVersionTargetsStatus(ctx, store.SetVersionTargetsStatusParams{Status: "PENDING_REVIEW", PostVersionID: v.ID,
		FromStatuses: []string{"DRAFT", "REJECTED", "APPROVED", "CANCELLED", "FAILED", "EXPIRED"}}); err != nil {
		return res, err
	}
	announce(ctx, q, post, events.ReviewRequested, "PENDING_REVIEW", "")
	if s.Notifier != nil {
		if _, err := s.Notifier.ApprovalRequested(ctx, q, post.WorkspaceID, post.BrandID, post.ID, post.Title, actor.UserID); err != nil {
			return res, err
		}
	}
	return res, nil
}

func (s *Service) markApproved(ctx context.Context, q *store.Queries, post store.Post, versionID uuid.UUID) error {
	if err := q.SetPostApprovedVersion(ctx, store.SetPostApprovedVersionParams{VersionID: &versionID, ID: post.ID}); err != nil {
		return err
	}
	return q.SetVersionTargetsStatus(ctx, store.SetVersionTargetsStatusParams{Status: "APPROVED", PostVersionID: versionID,
		FromStatuses: []string{"DRAFT", "PENDING_REVIEW", "REJECTED", "CANCELLED", "FAILED", "EXPIRED"}})
}

// Supersede closes the open request of a post (a new version was created); it returns the number closed.
func (s *Service) Supersede(ctx context.Context, q *store.Queries, post store.Post, reason string) (int64, error) {
	reason = locales.ReasonText(reason) // a status reason code, or a person's own words
	open, err := q.GetOpenApprovalForPost(ctx, post.ID)
	if db.IsNotFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if err := s.history(ctx, q, open, clampLevel(int(open.LevelsApproved)+1), "superseded", reason, Actor{Type: "system", Via: "automation"}); err != nil {
		return 0, err
	}
	return q.SupersedeOpenApprovals(ctx, post.ID)
}

func clampLevel(l int) int16 {
	return int16(max(1, min(5, l))) //nolint:gosec // G115: clamped to 1-5
}

func (s *Service) history(ctx context.Context, q *store.Queries, req store.ApprovalRequest, level int16, action, comment string, a Actor) error {
	typ := a.Type
	if typ == "" {
		typ = "system"
	}
	via := a.Via
	if via == "" {
		via = "web"
	}
	arg := store.InsertApprovalHistoryParams{WorkspaceID: req.WorkspaceID, ApprovalRequestID: req.ID, Level: level, Action: action, Comment: comment, ActorType: typ,
		ActorUserID: a.Person, ActorApiKeyID: a.APIKeyID, Via: via, ContentHash: req.ContentHash}
	_, err := q.InsertApprovalHistory(ctx, arg)
	return err
}

// --- HTTP ---------------------------------------------------------------------------------------------------------

var errPostNotFound = httpx.NotFound("post not found")

// LoadPost loads (and locks, when forUpdate) a post of the caller's workspace and brands.
func LoadPost(r *http.Request, q *store.Queries, forUpdate bool) (store.Post, error) {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, err := uuid.Parse(chi.URLParam(r, "postID"))
	if err != nil {
		return store.Post{}, errPostNotFound
	}
	var p store.Post
	if forUpdate {
		p, err = q.GetPostForUpdate(ctx, store.GetPostForUpdateParams{WorkspaceID: a.WorkspaceID, ID: id})
	} else {
		p, err = q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: id})
	}
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(p.BrandID)) {
		return store.Post{}, errPostNotFound
	}
	return p, err
}

type actionRequest struct {
	Comment     string `json:"comment"`
	ContentHash string `json:"content_hash"` // hex sha256 the person saw; must match the version that is submitted or decided
	// The version the person saw. The hash alone does not tell two versions with the same content but another campaign value apart.
	VersionID *uuid.UUID `json:"version_id"`
}

// stale refuses an action about another version than the one the person saw.
func (r actionRequest) stale(version uuid.UUID, hash []byte) error {
	if (r.VersionID == nil || *r.VersionID == version) && (r.ContentHash == "" || strings.EqualFold(r.ContentHash, hex.EncodeToString(hash))) {
		return nil
	}
	return httpx.Coded(http.StatusConflict, "content_changed", map[string]any{"reason": "stale"})
}

func decodeAction(w http.ResponseWriter, r *http.Request) (actionRequest, error) {
	var req actionRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			return req, err
		}
	}
	req.Comment = strings.TrimSpace(req.Comment)
	if utf8.RuneCountInString(req.Comment) > 4000 {
		return req, httpx.Validation{"comment": "max 4000 characters"}.Err()
	}
	return req, nil
}

// RequestDTO is the API view of an approval request.
type RequestDTO struct {
	ID             uuid.UUID       `json:"id"`
	PostID         uuid.UUID       `json:"post_id"`
	BrandID        uuid.UUID       `json:"brand_id"`
	PostVersionID  uuid.UUID       `json:"post_version_id"`
	ContentHash    string          `json:"content_hash"`
	Status         string          `json:"status"`
	RiskLevel      string          `json:"risk_level"`
	LevelsRequired int16           `json:"levels_required"`
	LevelsApproved int16           `json:"levels_approved"`
	Policy         json.RawMessage `json:"policy_snapshot"`
	SubmittedBy    string          `json:"submitted_by_type"`
	SubmittedAt    time.Time       `json:"submitted_at"`
	DecidedAt      *time.Time      `json:"decided_at"`
	Title          string          `json:"title,omitempty"`
	ContentKind    string          `json:"content_kind,omitempty"`
	Caption        string          `json:"caption,omitempty"`
	VersionNo      int32           `json:"version_no,omitempty"`
}

func toRequestDTO(r store.ApprovalRequest) RequestDTO {
	return RequestDTO{ID: r.ID, PostID: r.PostID, BrandID: r.BrandID, PostVersionID: r.PostVersionID, ContentHash: hex.EncodeToString(r.ContentHash), Status: r.Status,
		RiskLevel: r.RiskLevel, LevelsRequired: r.LevelsRequired, LevelsApproved: r.LevelsApproved, Policy: r.PolicySnapshot, SubmittedBy: r.SubmittedByType,
		SubmittedAt: r.SubmittedAt, DecidedAt: r.DecidedAt}
}

// HistoryDTO is one approval history entry.
type HistoryDTO struct {
	ID                uuid.UUID  `json:"id"`
	ApprovalRequestID uuid.UUID  `json:"approval_request_id"`
	Level             int16      `json:"level"`
	Action            string     `json:"action"`
	Comment           string     `json:"comment"`
	ActorType         string     `json:"actor_type"`
	ActorUserID       *uuid.UUID `json:"actor_user_id"`
	ActorAPIKeyID     *uuid.UUID `json:"actor_api_key_id"`
	ActorName         *string    `json:"actor_name"`
	Via               string     `json:"via"`
	ContentHash       string     `json:"content_hash"`
	CreatedAt         time.Time  `json:"created_at"`
}

func (s *Service) handlePending(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	rows, err := store.New(s.Pool).ListPendingApprovals(ctx, store.ListPendingApprovalsParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter()})
	if err != nil {
		return err
	}
	out := make([]RequestDTO, 0, len(rows))
	for _, x := range rows {
		d := toRequestDTO(store.ApprovalRequest{ID: x.ID, WorkspaceID: x.WorkspaceID, BrandID: x.BrandID, PostID: x.PostID, PostVersionID: x.PostVersionID,
			ContentHash: x.ContentHash, PolicySnapshot: x.PolicySnapshot, RiskLevel: x.RiskLevel, LevelsRequired: x.LevelsRequired, LevelsApproved: x.LevelsApproved,
			Status: x.Status, SubmittedByType: x.SubmittedByType, SubmittedAt: x.SubmittedAt, DecidedAt: x.DecidedAt})
		d.Title, d.ContentKind, d.Caption, d.VersionNo = x.Title, x.ContentKind, x.Caption, x.VersionNo
		out = append(out, d)
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleHistory(w http.ResponseWriter, r *http.Request) error {
	q := store.New(s.Pool)
	p, err := LoadPost(r, q, false)
	if err != nil {
		return err
	}
	reqs, err := q.ListApprovalsForPost(r.Context(), p.ID)
	if err != nil {
		return err
	}
	hist, err := q.ListApprovalHistoryForPost(r.Context(), p.ID)
	if err != nil {
		return err
	}
	rd := make([]RequestDTO, 0, len(reqs))
	for _, x := range reqs {
		rd = append(rd, toRequestDTO(x))
	}
	hd := make([]HistoryDTO, 0, len(hist))
	for _, h := range hist {
		hd = append(hd, HistoryDTO{ID: h.ID, ApprovalRequestID: h.ApprovalRequestID, Level: h.Level, Action: h.Action, Comment: h.Comment, ActorType: h.ActorType,
			ActorUserID: h.ActorUserID, ActorAPIKeyID: h.ActorApiKeyID, ActorName: h.ActorName, Via: h.Via, ContentHash: hex.EncodeToString(h.ContentHash), CreatedAt: h.CreatedAt})
	}
	httpx.Data(w, http.StatusOK, map[string]any{"requests": rd, "history": hd})
	return nil
}

// SubmitResponse is returned by POST /posts/{id}/submit.
type SubmitResponse struct {
	Request      RequestDTO      `json:"request"`
	AutoApproved bool            `json:"auto_approved"`
	PostStatus   string          `json:"post_status"`
	RiskReasons  []string        `json:"risk_reasons"`
	Issues       []compose.Issue `json:"issues"`
}

// ValidationError renders blocking composer issues as a 422; message is the first issue in English.
func ValidationError(issues []compose.Issue) error {
	details := map[string]string{}
	msg, blocking := "", []map[string]any{}
	for _, is := range issues {
		if is.Severity != compose.SeverityError {
			continue
		}
		key := is.Code
		if is.SocialAccountID != nil {
			key = is.SocialAccountID.String() + "." + is.Code
		}
		details[key] = is.Message
		if msg == "" {
			msg = is.Message
		}
		blocking = append(blocking, map[string]any{"social_account_id": is.SocialAccountID, "code": is.Code, "capability": is.Capability, "params": is.Params})
	}
	if msg == "" {
		msg = locales.English("errors.codes", "content_invalid", nil)
	}
	e := httpx.Unprocessable("content_invalid", msg)
	e.Details, e.Params = details, map[string]any{"issues": blocking}
	return e
}

func (s *Service) handleSubmit(w http.ResponseWriter, r *http.Request) error {
	req, err := decodeAction(w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out SubmitResponse
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		p, err := LoadPost(r, q, true)
		if err != nil {
			return err
		}
		if p.Status == "PENDING_REVIEW" {
			return httpx.Coded(http.StatusConflict, "already_pending", nil)
		}
		if !slices.Contains(submittable, p.Status) || p.CurrentVersionID == nil {
			e := httpx.Conflict("invalid_status", locales.English("errors.codes", "invalid_status", map[string]any{"status": p.Status}))
			e.Params = map[string]any{"status": p.Status}
			return e
		}
		v, err := q.GetPostVersion(ctx, *p.CurrentVersionID)
		if err != nil {
			return err
		}
		if req.ContentHash != "" && !strings.EqualFold(req.ContentHash, hex.EncodeToString(v.ContentHash)) {
			return versionConflict(p)
		}
		if err := CheckSeen(p, req.VersionID); err != nil {
			return err
		}
		c, err := compose.LoadVersion(ctx, q, p, v)
		if err != nil {
			return err
		}
		_, issues := compose.Check(c, v.CampaignUtm, true)
		if compose.HasErrors(issues) {
			return ValidationError(issues)
		}
		var opts []SubmitOption
		if req.VersionID != nil || req.ContentHash != "" {
			opts = append(opts, NamesVersion())
		}
		res, err := s.SubmitVersion(ctx, q, p, v, c, ActorFrom(ctx), req.Comment, opts...)
		if err != nil {
			return err
		}
		out = SubmitResponse{Request: toRequestDTO(res.Request), AutoApproved: res.AutoApproved, PostStatus: "PENDING_REVIEW", RiskReasons: res.RiskReasons, Issues: append([]compose.Issue{}, issues...)}
		if res.AutoApproved {
			out.PostStatus = "APPROVED"
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &p.BrandID, Action: "post.submit", TargetType: "post",
			TargetID: p.ID.String(), Metadata: map[string]any{"version_id": v.ID.String(), "auto_approved": res.AutoApproved, "risk_level": res.RiskLevel}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

const (
	actionApprove = "approved"
	actionReject  = "rejected"
	actionChanges = "changes_requested"
	actionRelease = "released" // published on somebody's own authority, not approved
)

func parsePolicy(raw json.RawMessage) Policy {
	p := workspace.DefaultApprovalPolicy()
	_ = json.Unmarshal(raw, &p)
	return p
}

// recipients of a decision: the submitter (user) and the post creator.
func decisionRecipients(req store.ApprovalRequest, p store.Post) []uuid.UUID {
	var out []uuid.UUID
	if req.SubmittedByUserID != nil {
		out = append(out, *req.SubmittedByUserID)
	}
	if p.CreatedByUserID != nil {
		out = append(out, *p.CreatedByUserID)
	}
	return out
}

// DecisionResponse is returned by approve/reject/request-changes.
type DecisionResponse struct {
	Request    RequestDTO `json:"request"`
	PostStatus string     `json:"post_status"`
	Level      int16      `json:"level"`
}

func (s *Service) decision(action string) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		body, err := decodeAction(w, r)
		if err != nil {
			return err
		}
		if action != actionApprove && body.Comment == "" {
			return httpx.Validation{"comment": "required: tell the author why"}.Err()
		}
		ctx := r.Context()
		a := identity.AccessFrom(ctx)
		actor := ActorFrom(ctx)
		var out DecisionResponse
		err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
			p, err := LoadPost(r, q, true)
			if err != nil {
				return err
			}
			req, err := q.GetOpenApprovalForPost(ctx, p.ID)
			if db.IsNotFound(err) {
				return httpx.Coded(http.StatusConflict, "no_pending_approval", nil)
			}
			if err != nil {
				return err
			}
			if p.CurrentVersionID == nil || *p.CurrentVersionID != req.PostVersionID {
				return httpx.Coded(http.StatusConflict, "content_changed", map[string]any{"reason": "edited"})
			}
			if err := body.stale(req.PostVersionID, req.ContentHash); err != nil {
				return err
			}
			policy := parsePolicy(req.PolicySnapshot)
			if actor.IsAI && !policy.AllowAISelfApproval {
				if err := checkAIDecision(ctx, q, p, actor); err != nil {
					return err
				}
			}
			if action == actionApprove {
				if err := checkPersonApproval(ctx, q, p, req, actor); err != nil {
					return err
				}
			}
			level := clampLevel(int(req.LevelsApproved) + 1)
			status := action
			switch action {
			case actionApprove:
				// AI agents only reach this point when the policy allows AI approval (allow_ai_self_approval).
				if actor.same(req.SubmittedByUserID, req.SubmittedByApiKeyID) && policy.RequireDifferentApprover {
					return httpx.Coded(http.StatusForbidden, "self_approval_forbidden", nil)
				}
				prior, err := q.ApprovalActorsForRequest(ctx, req.ID)
				if err != nil {
					return err
				}
				for _, pa := range prior {
					if actor.same(pa.ActorUserID, pa.ActorApiKeyID) {
						return httpx.Coded(http.StatusConflict, "already_approved", nil)
					}
				}
				if int(req.LevelsApproved)+1 < int(req.LevelsRequired) {
					status = "pending"
				}
				if err := s.history(ctx, q, req, level, actionApprove, body.Comment, actor); err != nil {
					return err
				}
				if err := q.UpdateApprovalRequest(ctx, store.UpdateApprovalRequestParams{Status: status, LevelsApproved: req.LevelsApproved + 1, ID: req.ID}); err != nil {
					return err
				}
				req.LevelsApproved++
				out.PostStatus = "PENDING_REVIEW"
				if status == actionApprove {
					if err := s.markApproved(ctx, q, p, req.PostVersionID); err != nil {
						return err
					}
					out.PostStatus = "APPROVED"
				} else if announce(ctx, q, p, events.ReviewRequested, out.PostStatus, ""); s.Notifier != nil {
					if _, err := s.Notifier.ApprovalRequested(ctx, q, p.WorkspaceID, p.BrandID, p.ID, p.Title+" ("+itoa(int(req.LevelsApproved)+1)+"/"+itoa(int(req.LevelsRequired))+")", actor.UserID); err != nil {
						return err
					}
				}
			case actionReject, actionChanges:
				if err := s.history(ctx, q, req, level, action, body.Comment, actor); err != nil {
					return err
				}
				if err := q.UpdateApprovalRequest(ctx, store.UpdateApprovalRequestParams{Status: action, LevelsApproved: req.LevelsApproved, ID: req.ID}); err != nil {
					return err
				}
				out.PostStatus = map[string]string{actionReject: "REJECTED", actionChanges: "DRAFT"}[action]
				if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: out.PostStatus, StatusReason: &body.Comment, ClearApproval: true, ID: p.ID}); err != nil {
					return err
				}
				if err := q.SetVersionTargetsStatus(ctx, store.SetVersionTargetsStatusParams{Status: out.PostStatus, PostVersionID: req.PostVersionID,
					FromStatuses: []string{"PENDING_REVIEW", "DRAFT", "APPROVED"}}); err != nil {
					return err
				}
			}
			req.Status = status
			out.Request, out.Level = toRequestDTO(req), level
			if status != "pending" {
				announce(ctx, q, p, events.ApprovalDecided, out.PostStatus, action)
			}
			if s.Notifier != nil && status != "pending" {
				if _, err := s.Notifier.ApprovalDecided(ctx, q, p.WorkspaceID, p.BrandID, p.ID, p.Title, action, body.Comment, decisionRecipients(req, p), actor.UserID); err != nil {
					return err
				}
			}
			return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &p.BrandID, Action: "post.approval." + action, TargetType: "post",
				TargetID: p.ID.String(), Metadata: map[string]any{"request_id": req.ID.String(), "level": level, "request_status": status, "via": actor.Via}})
		})
		if err != nil {
			return err
		}
		httpx.Data(w, http.StatusOK, out)
		return nil
	}
}

// checkAIDecision applies when the brand does not allow AI self-approval. An MCP client, whose user consented to the
// approve scope, may decide only on content no AI or MCP client created, edited or submitted; which client it was does
// not matter, so registering again changes nothing. AI agent API keys may never decide.
func checkAIDecision(ctx context.Context, q *store.Queries, p store.Post, actor Actor) error {
	if actor.Type == "mcp_oauth" {
		touched, err := q.PostTouchedByAI(ctx, store.PostTouchedByAIParams{WorkspaceID: p.WorkspaceID, PostID: p.ID})
		if err != nil {
			return err
		}
		if !touched {
			return nil
		}
		return httpx.Coded(http.StatusForbidden, "ai_self_approval_forbidden", nil)
	}
	return httpx.Coded(http.StatusForbidden, "ai_agent_cannot_approve", nil)
}

func itoa(n int) string { return strconv.Itoa(n) }

// checkPersonApproval keeps the approval for a signed-in person where the brand waits for one for what an ordinary API key
// sends, whatever the request was opened under (ADR-023). Such a key approves nothing there. An AI that may approve still
// decides neither on what an ordinary key had a hand in nor on text an AI wrote, except that an MCP client may, where
// checkAIDecision lets it, decide on what MCP clients created and submitted: no API key sent that.
func checkPersonApproval(ctx context.Context, q *store.Queries, p store.Post, req store.ApprovalRequest, actor Actor) error {
	if actor.Type == "user" {
		return nil
	}
	if wait, err := KeysWaitForAPerson(ctx, q, p.WorkspaceID, p.BrandID); err != nil || !wait {
		return err
	}
	refused := httpx.Coded(http.StatusForbidden, "person_approval_required", nil)
	if !actor.IsAI {
		return refused
	}
	if sent, err := q.PostSentByOrdinaryKey(ctx, store.PostSentByOrdinaryKeyParams{WorkspaceID: p.WorkspaceID, PostID: p.ID}); err != nil {
		return err
	} else if sent {
		return refused
	}
	if actor.Type == "mcp_oauth" && req.SubmittedByType == "mcp_oauth" && p.CreatedByType != "api_key" {
		return nil
	}
	if touched, err := q.PostTouchedByAI(ctx, store.PostTouchedByAIParams{WorkspaceID: p.WorkspaceID, PostID: p.ID}); err != nil || !touched {
		return err
	}
	return refused
}

var revocable = []string{"APPROVED", "SCHEDULED", "QUEUED", "PAUSED"}

func (s *Service) handleRevoke(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeAction(w, r)
	if err != nil {
		return err
	}
	if body.Comment == "" {
		return httpx.Validation{"comment": "required"}.Err()
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	actor := ActorFrom(ctx)
	if actor.IsAI {
		return httpx.Coded(http.StatusForbidden, "ai_agent_cannot_approve", nil)
	}
	var out DecisionResponse
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		p, err := LoadPost(r, q, true)
		if err != nil {
			return err
		}
		if !slices.Contains(revocable, p.Status) || p.ApprovedVersionID == nil {
			return httpx.Coded(http.StatusConflict, "not_revocable", nil)
		}
		req, err := q.LatestApprovedRequestForVersion(ctx, store.LatestApprovedRequestForVersionParams{PostID: p.ID, PostVersionID: *p.ApprovedVersionID})
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err := body.stale(*p.ApprovedVersionID, req.ContentHash); err != nil {
			return err
		}
		if err == nil {
			if err := s.history(ctx, q, req, clampLevel(int(req.LevelsApproved)), "revoked", body.Comment, actor); err != nil {
				return err
			}
			if err := q.UpdateApprovalRequest(ctx, store.UpdateApprovalRequestParams{Status: "revoked", LevelsApproved: req.LevelsApproved, ID: req.ID}); err != nil {
				return err
			}
			req.Status = "revoked"
			out.Request = toRequestDTO(req)
		}
		if err := s.StopScheduled(ctx, q, p, "approval_withdrawn"); err != nil {
			return err
		}
		if err := q.SetVersionTargetsStatus(ctx, store.SetVersionTargetsStatusParams{Status: "DRAFT", PostVersionID: *p.CurrentVersionID,
			FromStatuses: []string{"APPROVED", "SCHEDULED", "QUEUED", "PAUSED", "CANCELLED"}}); err != nil {
			return err
		}
		text, code, raw := locales.Reason("approval_revoked", map[string]any{"comment": body.Comment})
		if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: "DRAFT", StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ClearApproval: true, ID: p.ID}); err != nil {
			return err
		}
		out.PostStatus = "DRAFT"
		announce(ctx, q, p, events.ApprovalDecided, out.PostStatus, "revoked")
		if s.Notifier != nil {
			if _, err := s.Notifier.ApprovalDecided(ctx, q, p.WorkspaceID, p.BrandID, p.ID, p.Title, "revoked", body.Comment, decisionRecipients(req, p), actor.UserID); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &p.BrandID, Action: "post.approval.revoked", TargetType: "post",
			TargetID: p.ID.String(), Metadata: map[string]any{"previous_status": p.Status}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// StopScheduled cancels publishing of the current version's scheduled/queued/paused targets (via the engine when
// wired, otherwise by cancelling open jobs directly).
func (s *Service) StopScheduled(ctx context.Context, q *store.Queries, p store.Post, reason string) error {
	if p.CurrentVersionID == nil {
		return nil
	}
	return s.StopVersion(ctx, q, p.WorkspaceID, *p.CurrentVersionID, reason)
}

// StopVersion cancels scheduled publishing of one version's targets.
func (s *Service) StopVersion(ctx context.Context, q *store.Queries, workspaceID, versionID uuid.UUID, reason string) error {
	ids, err := q.ListActiveTargetIDsForVersion(ctx, versionID)
	if err != nil || len(ids) == 0 {
		return err
	}
	if s.Engine != nil {
		return s.Engine.CancelTargets(ctx, q, workspaceID, ids, reason)
	}
	if _, err := q.CancelOpenJobsForTargets(ctx, ids); err != nil {
		return err
	}
	text, code, raw := locales.Reason(reason, nil)
	return q.SetVersionTargetsStatus(ctx, store.SetVersionTargetsStatusParams{Status: "CANCELLED", StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, PostVersionID: versionID,
		FromStatuses: []string{"SCHEDULED", "QUEUED", "PAUSED"}})
}

// ReturnToDraft takes a post off the schedule and back to a draft that has to be approved again. A post with published
// or running destinations keeps its state; only what is still held is cancelled. The caller holds the post lock.
func (s *Service) ReturnToDraft(ctx context.Context, q *store.Queries, p store.Post, reason string, actor Actor) error {
	if p.CurrentVersionID == nil {
		return nil
	}
	targets, err := q.ListTargetsForVersion(ctx, *p.CurrentVersionID)
	if err != nil {
		return err
	}
	for _, t := range targets {
		switch t.Status {
		case "PUBLISHED", "PROCESSING", "UNKNOWN":
			return s.StopScheduled(ctx, q, p, reason)
		}
	}
	if p.ApprovedVersionID != nil {
		req, err := q.LatestApprovedRequestForVersion(ctx, store.LatestApprovedRequestForVersionParams{PostID: p.ID, PostVersionID: *p.ApprovedVersionID})
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := s.history(ctx, q, req, clampLevel(int(req.LevelsApproved)), "revoked", locales.ReasonText(reason), actor); err != nil {
				return err
			}
			if err := q.UpdateApprovalRequest(ctx, store.UpdateApprovalRequestParams{Status: "revoked", LevelsApproved: req.LevelsApproved, ID: req.ID}); err != nil {
				return err
			}
		}
	}
	if err := s.StopScheduled(ctx, q, p, reason); err != nil {
		return err
	}
	if err := q.SetVersionTargetsStatus(ctx, store.SetVersionTargetsStatusParams{Status: "DRAFT", PostVersionID: *p.CurrentVersionID,
		FromStatuses: []string{"APPROVED", "SCHEDULED", "QUEUED", "PAUSED", "CANCELLED"}}); err != nil {
		return err
	}
	text, code, raw := locales.Reason(reason, nil)
	return q.SetPostStatus(ctx, store.SetPostStatusParams{Status: "DRAFT", StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ClearApproval: true, ID: p.ID})
}

func (s *Service) handleComment(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeAction(w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	if !a.Has(rbac.PermPostsDraft) && !a.Has(rbac.PermPostsApprove) {
		return httpx.Forbidden("forbidden", "you do not have permission for this action")
	}
	if body.Comment == "" {
		return httpx.Validation{"comment": "required"}.Err()
	}
	var out HistoryDTO
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		p, err := LoadPost(r, q, false)
		if err != nil {
			return err
		}
		req, err := q.LatestApprovalRequestForPost(ctx, p.ID)
		if db.IsNotFound(err) {
			return httpx.Coded(http.StatusConflict, "no_approval_request", nil)
		}
		if err != nil {
			return err
		}
		if err := body.stale(req.PostVersionID, req.ContentHash); err != nil {
			return err
		}
		actor := ActorFrom(ctx)
		if err := s.history(ctx, q, req, clampLevel(int(req.LevelsApproved)+1), "commented", body.Comment, actor); err != nil {
			return err
		}
		out = HistoryDTO{ApprovalRequestID: req.ID, Action: "commented", Comment: body.Comment, ActorType: actor.Type, ActorUserID: actor.UserID, ActorAPIKeyID: actor.APIKeyID,
			Via: actor.Via, ContentHash: hex.EncodeToString(req.ContentHash), CreatedAt: s.now().UTC()}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &p.BrandID, Action: "post.approval.commented", TargetType: "post",
			TargetID: p.ID.String()})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

// announce queues the event webhook of an approval step. decision is empty for a request.
func announce(ctx context.Context, q *store.Queries, p store.Post, event, status, decision string) {
	events.Emit(ctx, q, events.Body{Event: event, WorkspaceID: p.WorkspaceID, BrandID: p.BrandID, PostID: &p.ID, Status: status, Decision: decision})
}
