package automation

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/ai"
	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/events"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	maxChainDepth = 3
	staleRun      = 10 * time.Minute
)

// Engine is the part of *publishing.Engine the actions need.
type Engine interface {
	Schedule(ctx context.Context, q *store.Queries, in publishing.ScheduleInput) ([]publishing.TargetSchedule, error)
	CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, reason string) error
}

// Generator writes text with AI; *ai.Service implements it.
type Generator interface {
	Generate(ctx context.Context, req ai.Request) (ai.Result, error)
}

// Service runs automations.
type Service struct {
	Pool     *pgxpool.Pool
	Keys     *security.Keyring
	Engine   Engine
	Approval *approval.Service
	Notifier *notify.Notifier // optional
	AI       Generator        // optional; rules that use AI fail without it
	Webhooks *safehttp.Client
	Now      func() time.Time
	// Plans holds the limits of a hosted installation; nil (the normal case) allows everything.
	Plans *plans.Guard
	// Deferred makes Tick queue runs for the worker instead of running them (set in the scheduler).
	Deferred bool
	// Media takes the picture of an article into the brand library for drafts; optional.
	Media MediaImporter

	senderOnce sync.Once
	events     *events.Service
	// Limiter is shared by all API instances for what a person sends by hand; nil limits per process. Set it before Routes.
	Limiter ratelimit.Limiter
}

// New builds the service.
func New(pool *pgxpool.Pool, keys *security.Keyring, engine Engine, approvalSvc *approval.Service, notifier *notify.Notifier, gen Generator) *Service {
	return &Service{Pool: pool, Keys: keys, Engine: engine, Approval: approvalSvc, Notifier: notifier, AI: gen,
		Webhooks: safehttp.New(safehttp.Options{MaxRedirects: -1}), Now: time.Now}
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

const pictureTimeout = 20 * time.Second

// MediaImporter downloads a picture into a brand library; *media.Service implements it.
type MediaImporter interface {
	ImportImage(ctx context.Context, workspaceID, brandID uuid.UUID, rawURL, altText string) (store.MediaAsset, error)
}

// picture is the article's picture as an attachment, or why there is none. It is fetched before the transaction of
// the run; a picture that cannot be had leaves a draft without one, never a failed run.
type picture struct {
	media  []compose.Media
	detail string
}

func (s *Service) articlePicture(ctx context.Context, a store.Automation, sit situation) picture {
	if s.Media == nil || sit.article == nil || sit.article.FeatureImageUrl == nil || *sit.article.FeatureImageUrl == "" {
		return picture{}
	}
	// The picture has its own short time: the run, and an AI text already paid for, must not be lost to it.
	ictx, cancel := context.WithTimeout(ctx, pictureTimeout)
	defer cancel()
	asset, err := s.Media.ImportImage(ictx, a.WorkspaceID, a.BrandID, *sit.article.FeatureImageUrl, sit.article.Title)
	if err != nil {
		// The error can name internal addresses: it goes to the log, the run says only what it means.
		slog.WarnContext(ctx, "automation: article picture not used", "automation_id", a.ID, "err", err)
		return picture{detail: "article picture not used: it could not be fetched or is not a usable picture"}
	}
	m := compose.Media{AssetID: asset.ID, Kind: asset.Kind, Status: asset.Status, MimeType: asset.MimeType, SizeBytes: asset.SizeBytes, AltText: asset.AltText,
		Crop: map[string]any{}}
	if asset.Width != nil && asset.Height != nil {
		m.Width, m.Height = int(*asset.Width), int(*asset.Height)
	}
	return picture{media: []compose.Media{m}}
}

// Event is one occurrence of a trigger. Key identifies it: the same key never runs twice for an automation.
type Event struct {
	WorkspaceID uuid.UUID   `json:"workspace_id"`
	BrandID     uuid.UUID   `json:"brand_id"`
	Trigger     string      `json:"trigger"`
	Key         string      `json:"key"`
	ArticleID   *uuid.UUID  `json:"article_id,omitempty"`
	PostID      *uuid.UUID  `json:"post_id,omitempty"`
	Note        string      `json:"note,omitempty"`
	Chain       []uuid.UUID `json:"chain,omitempty"` // automations that led to this event
	Data        *Payload    `json:"data,omitempty"`  // webhook_received
}

// Step is the outcome of one action.
type Step struct {
	Type   string `json:"type"`
	Status string `json:"status"` // done | skipped | waiting | planned
	Detail string `json:"detail,omitempty"`
}

// Output is what a run did.
type Output struct {
	Checks          []Check    `json:"checks,omitempty"`
	Steps           []Step     `json:"steps,omitempty"`
	PostID          *uuid.UUID `json:"post_id,omitempty"`
	PendingSchedule bool       `json:"pending_schedule,omitempty"`
	Issues          []ai.Issue `json:"issues,omitempty"`
	ScheduleAt      *time.Time `json:"schedule_at,omitempty"` // create_reminder: the exact time, not the next free slot
	Deadline        *time.Time `json:"deadline,omitempty"`    // the deadline the reminder was planned from
	ReminderKey     string     `json:"reminder_key,omitempty"`
}

// OnArticle is subscribed to article events of the integrations module.
func (s *Service) OnArticle(ctx context.Context, ev integrations.ArticleEvent) error {
	trigger := map[string]string{integrations.EventPublished: TriggerArticlePublished, integrations.EventUpdated: TriggerArticleUpdated,
		integrations.EventUnpublished: TriggerArticleUnpublished, integrations.EventDeleted: TriggerArticleUnpublished}[ev.Event]
	list, err := s.q().AutoListActiveForTrigger(ctx, store.AutoListActiveForTriggerParams{WorkspaceID: ev.WorkspaceID, BrandID: ev.BrandID, TriggerType: trigger})
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range list {
		id := ev.ArticleID
		errs = append(errs, s.Fire(ctx, a, Event{WorkspaceID: ev.WorkspaceID, BrandID: ev.BrandID, Trigger: trigger,
			Key: fmt.Sprintf("article:%s:%s:%d", id, ev.Event, ev.Revision), ArticleID: &id}))
	}
	return errors.Join(errs...)
}

// claim records the run. It returns nil when this event must not run (again).
func (s *Service) claim(ctx context.Context, a *store.Automation, ev Event) (*store.AutomationRun, error) {
	var out *store.AutomationRun
	busy := false
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// The automation lock makes the rate limit exact under concurrent events.
		cur, err := q.AutoGetForUpdate(ctx, store.AutoGetForUpdateParams{WorkspaceID: a.WorkspaceID, ID: a.ID})
		if db.IsNotFound(err) || (err == nil && cur.Status != "active") {
			return nil
		}
		if err != nil {
			return err
		}
		*a = cur // run exactly the version that is recorded
		old, err := q.AutoGetRunByKey(ctx, store.AutoGetRunByKeyParams{AutomationID: a.ID, DedupeKey: ev.Key})
		if err == nil {
			if old.Status != "running" {
				return nil
			}
			run, err := q.AutoReclaimStaleRun(ctx, store.AutoReclaimStaleRunParams{ID: old.ID, StaleBefore: s.Now().Add(-staleRun)})
			if db.IsNotFound(err) {
				busy = true
				return nil
			}
			if err == nil {
				out = &run
			}
			return err
		}
		if !db.IsNotFound(err) {
			return err
		}
		status := "running"
		if len(ev.Chain) >= maxChainDepth || slices.Contains(ev.Chain, a.ID) {
			status = "skipped_loop"
		} else {
			n, err := q.AutoCountRecentRuns(ctx, store.AutoCountRecentRunsParams{AutomationID: a.ID, Since: s.Now().Add(-time.Hour)})
			if err != nil {
				return err
			}
			if n >= int64(cur.MaxRunsPerHour) {
				status = "skipped_rate"
			}
		}
		input, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		arg := store.AutoInsertRunParams{WorkspaceID: a.WorkspaceID, AutomationID: a.ID, AutomationVersion: cur.Version, TriggerEvent: ev.Trigger,
			DedupeKey: ev.Key, Chain: append([]uuid.UUID{}, ev.Chain...), ChainDepth: int16(min(len(ev.Chain), 10)), Status: status, Input: input, Output: []byte("{}")} //nolint:gosec // G115: clamped
		if status != "running" {
			now := s.Now()
			arg.FinishedAt = &now
		}
		run, err := q.AutoInsertRun(ctx, arg)
		if db.IsNotFound(err) {
			return nil
		}
		if err == nil && status == "running" {
			out = &run
		}
		return err
	})
	if busy {
		return nil, errors.New("automation: this run is already in progress")
	}
	return out, err
}

// Fire runs one automation for one event, at most once per event key.
func (s *Service) Fire(ctx context.Context, a store.Automation, ev Event) error {
	// A plan without automation keeps the rules but does not run them.
	if on, err := s.Plans.Allowed(ctx, s.q(), a.WorkspaceID, plans.FeatureAutomation); err != nil || !on {
		return err
	}
	run, err := s.claim(ctx, &a, ev)
	if err != nil || run == nil {
		return err
	}
	return s.execute(ctx, a, *run, ev)
}

// situation is the data of an event as it is now.
type situation struct {
	facts    Facts
	brand    store.Brand
	article  *store.Article
	post     *store.Post
	accounts []store.SocialAccount
	data     *Payload
	expired  bool
	reminder bool // the post counts down to the article's deadline: its expiry always holds
}

func (s *Service) situationOf(ctx context.Context, q *store.Queries, a store.Automation, ev Event) (situation, error) {
	var sit situation
	brand, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: a.BrandID})
	if err != nil {
		return sit, err
	}
	sit.brand = brand
	loc, err := time.LoadLocation(brand.Timezone)
	if err != nil {
		loc = time.UTC
	}
	sit.facts.Now = s.Now().In(loc)
	ids, err := q.TcasListActiveAccountIDs(ctx, store.TcasListActiveAccountIDsParams{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID})
	if err != nil {
		return sit, err
	}
	for _, id := range ids {
		acct, err := q.GetSocialAccountByID(ctx, id)
		if err != nil {
			return sit, err
		}
		sit.accounts = append(sit.accounts, acct)
		sit.facts.Platforms = append(sit.facts.Platforms, acct.Provider)
	}
	if ev.ArticleID != nil {
		art, err := q.IntgGetArticle(ctx, store.IntgGetArticleParams{WorkspaceID: a.WorkspaceID, ID: *ev.ArticleID})
		if err != nil {
			return sit, err
		}
		if art.BrandID != a.BrandID {
			return sit, errors.New("automation: article of another brand")
		}
		sit.article = &art
		sit.facts.Title, sit.facts.Text, sit.facts.Tags = art.Title, art.Excerpt+"\n"+art.BodyText, art.Tags
		sit.facts.ContentStatus, sit.facts.HasMedia = art.Status, art.FeatureImageUrl != nil
		sit.expired = art.ExpiresAt != nil && !art.ExpiresAt.After(s.Now())
	}
	if d := ev.Data; d != nil {
		sit.data = d
		sit.facts.Title, sit.facts.Text, sit.facts.Tags = d.Title, d.Text, d.Tags
	}
	if ev.PostID != nil {
		p, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: *ev.PostID})
		if err != nil {
			return sit, err
		}
		if p.BrandID != a.BrandID {
			return sit, errors.New("automation: post of another brand")
		}
		sit.post = &p
		sit.facts.Title, sit.facts.ContentStatus, sit.facts.ApprovalStatus = p.Title, p.Status, "not_approved"
		if p.ApprovedVersionID != nil {
			sit.facts.ApprovalStatus = "approved"
		}
	}
	now := s.Now().In(loc)
	spent, err := q.AISpentThisMonth(ctx, store.AISpentThisMonthParams{BrandID: &a.BrandID,
		UsageMonth: pgtype.Date{Time: time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), Valid: true}})
	if err != nil {
		return sit, err
	}
	left := ai.MonthlyBudgetUSD(brand.AiSettings) - float64(spent.SpentUsdMicros)/1e6
	sit.facts.BudgetRemaining = &left
	return sit, nil
}

// skipReason explains why the event no longer calls for work.
func skipReason(ev Event, sit situation) string {
	switch {
	case sit.brand.Status != "active":
		return "brand_archived"
	case sit.article != nil && ev.Trigger != TriggerArticleUnpublished && sit.article.Status != "published":
		return "article_no_longer_published"
	case sit.article != nil && ev.Trigger != TriggerArticleUnpublished && sit.expired:
		return "expired"
	}
	return ""
}

func (s *Service) finish(ctx context.Context, q *store.Queries, a store.Automation, run store.AutomationRun, status string, out Output, cause string) error {
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	var msg *string
	if cause != "" {
		msg = &cause
	}
	if err := q.AutoFinishRun(ctx, store.AutoFinishRunParams{Status: status, Output: raw, Error: msg, ID: run.ID}); err != nil {
		return err
	}
	return q.AutoTouchLastRun(ctx, a.ID)
}

// fail records a failed run and tells the managers. It uses its own transaction.
func (s *Service) fail(ctx context.Context, a store.Automation, run store.AutomationRun, out Output, cause error) error {
	ctx = context.WithoutCancel(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		if err := s.finish(ctx, q, a, run, "failed", out, clip(cause.Error(), 500)); err != nil {
			return err
		}
		// A rule that runs into the plan fails on every event: one notice per limit and month is enough.
		if first, err := s.Plans.FirstNotice(ctx, q, a.WorkspaceID, cause); err != nil || !first {
			return err
		}
		return s.send(ctx, q, a, "automation_failed", "automation_failed", map[string]any{"name": a.Name, "detail": clip(cause.Error(), 500)}, "/automations/"+a.ID.String(), rbac.PermAutomationManage)
	})
}

func (s *Service) send(ctx context.Context, q *store.Queries, a store.Automation, typ, code string, params map[string]any, link, perm string) error {
	if s.Notifier == nil {
		return nil
	}
	users, err := notify.Members(ctx, q, a.WorkspaceID, a.BrandID, perm)
	if err != nil {
		return err
	}
	brand := a.BrandID
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: a.WorkspaceID, BrandID: &brand, Type: typ, Severity: notify.SeverityWarning,
		Title: plain(params["title"]), Body: plain(params["body"]), Code: code, Params: params, LinkPath: link, Data: map[string]any{"automation_id": a.ID}}, users)
	return err
}

// plain is a text a person wrote, used when a notification has no catalogue code.
func plain(v any) string {
	s, _ := v.(string)
	return s
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func expand(tmpl string, sit situation) string {
	var title, url, excerpt string
	if sit.article != nil {
		title, url, excerpt = sit.article.Title, integrations.PublicURL(*sit.article), sit.article.Excerpt
	} else if sit.post != nil {
		title = sit.post.Title
	} else if sit.data != nil {
		title, url, excerpt = sit.data.Title, sit.data.URL, sit.data.Text
	}
	return strings.TrimSpace(strings.NewReplacer("{{title}}", title, "{{url}}", url, "{{excerpt}}", excerpt).Replace(tmpl))
}

type written struct {
	captions map[string]string // by social network
	issues   []ai.Issue
	review   bool
}

// write asks the AI for one caption per platform. It runs outside any transaction.
func (s *Service) write(ctx context.Context, a store.Automation, act Action, sit situation) (written, error) {
	w := written{captions: map[string]string{}}
	if s.AI == nil {
		return w, errors.New("AI is not configured")
	}
	req := ai.Request{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, Task: "caption", ActorType: "automation", Instructions: expand(act.Template, sit)}
	if sit.article != nil {
		req.Sources = []string{ai.ArticleSource(*sit.article)}
	}
	// One call per network, side by side: the whole run has to fit in one background task.
	var platforms []string
	for _, acct := range targetsOf(act, sit) {
		if network := social.Network(acct.Provider); !slices.Contains(platforms, network) {
			platforms = append(platforms, network)
		}
	}
	results := make([]ai.Result, len(platforms))
	errs := make([]error, len(platforms))
	var wg sync.WaitGroup
	for i, platform := range platforms {
		wg.Go(func() {
			r := req
			r.Platform = platform
			results[i], errs[i] = s.AI.Generate(ctx, r)
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return w, err
	}
	for i, platform := range platforms {
		w.captions[platform] = results[i].Text
		w.issues = append(w.issues, results[i].Issues...)
		w.review = w.review || results[i].NeedsReview
	}
	return w, nil
}

func targetsOf(act Action, sit situation) []store.SocialAccount {
	if len(act.AccountIDs) == 0 {
		return sit.accounts
	}
	var out []store.SocialAccount
	for _, a := range sit.accounts {
		if slices.Contains(act.AccountIDs, a.ID) {
			out = append(out, a)
		}
	}
	return out
}

// FormatOf is the format a text post takes on a platform.
func FormatOf(provider string) string { return compose.DefaultFormat(provider) }

func (s *Service) createDraft(ctx context.Context, q *store.Queries, a store.Automation, act Action, sit situation, w *written, pic picture) (store.Post, Step, error) {
	step := Step{Type: act.Type, Status: "done"}
	tmpl := act.Template
	if tmpl == "" {
		tmpl = "{{title}}\n{{url}}"
	}
	content := compose.Content{Caption: expand(tmpl, sit), ContentKind: "feed"}
	if !act.AttachPicture {
		pic = picture{}
	}
	var withPicture, without []uuid.UUID
	author := posts.AuthorSystem
	if w != nil || a.AiAuthored {
		author = posts.AuthorAutomation // AI wrote the text: the approval rules treat the post as AI-created
	}
	if sit.article != nil {
		content.LinkURL = integrations.PublicURL(*sit.article)
	} else if sit.data != nil {
		if _, err := safehttp.ValidateURL(sit.data.URL); err == nil {
			content.LinkURL = sit.data.URL
		}
	}
	var skipped []string
	for _, acct := range targetsOf(act, sit) {
		t := compose.Target{SocialAccountID: acct.ID, Provider: acct.Provider, Format: FormatOf(acct.Provider), Options: map[string]any{}}
		if w != nil {
			text := w.captions[social.Network(acct.Provider)]
			t.Caption = &text
			content.Caption = text
		}
		probe := content
		probe.Targets = []compose.Target{t}
		fits := func(media []compose.Media) bool {
			probe.Media = media
			_, issues := compose.Check(probe, "", true)
			return !compose.HasErrors(issues)
		}
		switch {
		case len(pic.media) > 0 && fits(pic.media):
			withPicture = append(withPicture, acct.ID)
		case fits(nil):
			// The picture breaks a rule of this platform: the text goes without it.
			without = append(without, acct.ID)
		default:
			skipped = append(skipped, acct.Provider)
			continue
		}
		content.Targets = append(content.Targets, t)
	}
	switch {
	case len(without) == 0:
		if len(withPicture) > 0 {
			content.Media = pic.media
		}
	default: // only the platforms that take it get the picture
		for _, id := range withPicture {
			for _, m := range pic.media {
				target := id
				m.TargetAccountID = &target
				content.Media = append(content.Media, m)
			}
		}
	}
	if len(skipped) > 0 {
		step.Detail = "skipped (media or length rules): " + strings.Join(skipped, ", ")
	}
	if pic.detail != "" {
		step.Detail = strings.TrimPrefix(step.Detail+"; "+pic.detail, "; ")
	}
	if len(content.Targets) == 0 {
		step.Status = "skipped"
		return store.Post{}, step, nil
	}
	var expires *time.Time
	if sit.article != nil {
		expires = sit.article.ExpiresAt
	}
	post, _, err := posts.CreateDraft(ctx, q, posts.Draft{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, Title: cmp.Or(expand("{{title}}", sit), a.Name), Author: author,
		Content: content, Note: "automation " + a.Name, ExpiresAt: expires, StrictExpiry: sit.reminder})
	if err != nil {
		return post, step, err
	}
	if a.ByApiKey {
		if err := q.MarkPostByKeyRule(ctx, store.MarkPostByKeyRuleParams{WorkspaceID: a.WorkspaceID, ID: post.ID}); err != nil {
			return post, step, err
		}
	}
	if sit.article != nil {
		if err := integrations.LinkPost(ctx, q, *sit.article, post.ID); err != nil {
			return post, step, err
		}
	}
	return post, step, nil
}

func (s *Service) submit(ctx context.Context, q *store.Queries, a store.Automation, postID uuid.UUID, aiText, review bool) (string, error) {
	post, err := q.GetPostByIDForUpdate(ctx, postID)
	if err != nil || post.CurrentVersionID == nil {
		return "", err
	}
	if post.Status != "DRAFT" {
		return "post is " + post.Status, nil
	}
	v, err := q.GetPostVersion(ctx, *post.CurrentVersionID)
	if err != nil {
		return "", err
	}
	content, err := compose.LoadVersion(ctx, q, post, v)
	if err != nil {
		return "", err
	}
	// Whoever last wrote the rule counts as the author, so "different approver" policies hold. Text an AI client put
	// into the rule is AI text too, and always gets a person.
	aiText, review = aiText || a.AiAuthored, review || a.AiAuthored
	// Nothing an ordinary API key does releases a post where the brand waits for a person: a rule it wrote asks too (ADR-023).
	if a.ByApiKey {
		wait, err := approval.KeysWaitForAPerson(ctx, q, a.WorkspaceID, a.BrandID)
		if err != nil {
			return "", err
		}
		review = review || wait
	}
	editor := a.UpdatedByUserID
	if editor == nil {
		editor = a.CreatedByUserID
	}
	actor := approval.Actor{Type: "system", IsAI: aiText, Via: "automation", Person: editor}
	if aiText {
		actor.Type = "automation"
	}
	var opts []approval.SubmitOption
	if review {
		opts = append(opts, approval.ForceReview()) // AI text stating dates, numbers or links always gets a person
	}
	res, err := s.Approval.SubmitVersion(ctx, q, post, v, content, actor, "automation: "+a.Name, opts...)
	if err != nil {
		return "", err
	}
	if res.AutoApproved {
		return "approved by brand policy", nil
	}
	return "waiting for review", nil
}

// trySchedule puts an approved post into the next free slot. It reports false while the post is not approved.
func (s *Service) trySchedule(ctx context.Context, q *store.Queries, postID uuid.UUID, at *time.Time) (bool, string, error) {
	post, err := q.GetPostByIDForUpdate(ctx, postID)
	if err != nil || post.CurrentVersionID == nil {
		return true, "post is gone", err
	}
	switch {
	case post.DeletedAt != nil || (post.Status != "DRAFT" && post.Status != "PENDING_REVIEW" && post.Status != "APPROVED"):
		return true, "post is " + post.Status + "; left as it is", nil
	case post.Status != "APPROVED" || post.ApprovedVersionID == nil || *post.ApprovedVersionID != *post.CurrentVersionID:
		return false, "waiting for approval", nil
	}
	in := publishing.ScheduleInput{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, VersionID: *post.CurrentVersionID,
		Mode: publishing.ModeNextSlot, ActorType: "automation"}
	if at != nil {
		// A reminder goes out at its time or not at all: "3 days left" is not true later.
		if !at.After(s.Now()) {
			return true, "missed: approved after the reminder time", nil
		}
		in.Mode, in.At = publishing.ModeAt, at
	}
	out, err := s.Engine.Schedule(ctx, q, in)
	if err != nil {
		return true, "", err
	}
	if len(out) == 0 {
		return true, "nothing to schedule", nil
	}
	return true, "scheduled at " + out[0].ScheduledAt.Format(time.RFC3339), nil
}

// execute runs a claimed run. All database effects commit together with the run result, so a run that dies half way
// leaves nothing behind and can safely run again.
func (s *Service) execute(ctx context.Context, a store.Automation, run store.AutomationRun, ev Event) error {
	var out Output
	var actions []Action
	if err := json.Unmarshal(a.Actions, &actions); err != nil {
		return s.fail(ctx, a, run, out, err)
	}
	sit, err := s.situationOf(ctx, s.q(), a, ev)
	if err != nil {
		return s.fail(ctx, a, run, out, err)
	}
	ok, checks, err := evaluate(a.Conditions, sit.facts)
	if err != nil {
		return s.fail(ctx, a, run, out, err)
	}
	out.Checks = checks
	if why := skipReason(ev, sit); why != "" || !ok {
		return db.InTx(ctx, s.Pool, func(q *store.Queries) error { return s.finish(ctx, q, a, run, "condition_false", out, why) })
	}
	var w *written
	for _, act := range actions {
		if act.Type == ActionCreateDraft && act.UseAI {
			res, err := s.write(ctx, a, act, sit)
			if err != nil {
				return s.fail(ctx, a, run, out, err)
			}
			w, out.Issues = &res, res.issues
		}
	}
	var pic picture
	if slices.ContainsFunc(actions, func(act Action) bool { return act.Type == ActionCreateDraft && act.AttachPicture }) {
		pic = s.articlePicture(ctx, a, sit)
	}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		out.Steps, out.PostID, out.PendingSchedule = nil, nil, false
		status := "succeeded"
		postID := ev.PostID
		if _, err := q.AutoLockRunningRun(ctx, run.ID); db.IsNotFound(err) {
			return nil // another execution of this run already finished it
		} else if err != nil {
			return err
		}
		// The article may have changed while the AI was writing: its newer event has its own run.
		if sit.article != nil {
			now, err := q.AutoLockArticle(ctx, store.AutoLockArticleParams{WorkspaceID: a.WorkspaceID, ID: sit.article.ID})
			if err != nil {
				return err
			}
			if now.Revision != sit.article.Revision || now.Status != sit.article.Status {
				return s.finish(ctx, q, a, run, "condition_false", out, "article_changed_during_run")
			}
		}
		for i, act := range actions {
			step := Step{Type: act.Type, Status: "done"}
			switch act.Type {
			case ActionCreateDraft:
				var text *written
				if act.UseAI {
					text = w
				}
				post, st, err := s.createDraft(ctx, q, a, act, sit, text, pic)
				if err != nil {
					return err
				}
				step, postID = st, nil
				if st.Status == "done" {
					postID, out.PostID = &post.ID, &post.ID
				}
			case ActionRequestApproval:
				switch {
				case out.PostID == nil:
					step.Status, step.Detail = "skipped", "no draft in this run"
				case len(out.Issues) > 0:
					// Unsupported facts block the submission until a person has fixed or confirmed them.
					status, step.Status, step.Detail = "needs_review", "skipped", "the AI text states facts the source does not support"
					if err := s.send(ctx, q, a, notify.TypeApprovalRequested, "automation_ai_review",
						map[string]any{"name": a.Name}, "/posts/"+out.PostID.String(), rbac.PermPostsApprove); err != nil {
						return err
					}
				default:
					detail, err := s.submit(ctx, q, a, *out.PostID, w != nil, (w != nil && w.review) || sit.data != nil)
					if err != nil {
						return err
					}
					step.Detail = detail
				}
			case ActionReminder:
				st, err := s.createReminder(ctx, q, a, act, sit, ev, w, &out)
				if err != nil {
					return err
				}
				step = st
			case ActionUpdatePost:
				detail, err := s.queueUpdate(ctx, q, a, act, sit)
				if err != nil {
					return err
				}
				step.Detail = detail
			case ActionSchedulePost:
				if postID == nil {
					step.Status, step.Detail = "skipped", "no post"
					break
				}
				// Scheduling runs after this commit, in its own transaction, so a full calendar cannot undo the draft.
				step.Status, step.Detail, out.PendingSchedule, out.PostID = "waiting", "waiting for approval or a free time", true, postID
			case ActionNotify:
				link := "/automations/" + a.ID.String()
				if postID != nil {
					link = "/posts/" + postID.String()
				}
				if err := s.send(ctx, q, a, "system", "", map[string]any{"title": a.Name, "body": expand(act.Message, sit)}, link, rbac.PermPostsApprove); err != nil { // the person's own words
					return err
				}
			case ActionCancelPosts:
				detail, err := s.queueCancel(ctx, q, a, sit)
				if err != nil {
					return err
				}
				step.Detail = detail
			case ActionWebhook:
				if err := s.queueWebhook(ctx, q, a, run.ID, i, *act.WebhookID, ev, postID); err != nil {
					return err
				}
				step.Detail = "queued"
			default:
				return fmt.Errorf("unknown action %q", act.Type)
			}
			out.Steps = append(out.Steps, step)
		}
		if err := audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &a.BrandID, Action: "automation.run", TargetType: "automation",
			TargetID: a.ID.String(), Metadata: map[string]any{"run_id": run.ID.String(), "trigger": ev.Trigger, "status": status}}); err != nil {
			return err
		}
		return s.finish(ctx, q, a, run, status, out, "")
	})
	if err != nil {
		out.Steps, out.PostID, out.PendingSchedule = nil, nil, false
		return s.fail(ctx, a, run, out, err)
	}
	if out.PendingSchedule {
		// The run is committed; if scheduling its post fails now, the periodic job tries again.
		if err := s.schedulePost(ctx, run); err != nil {
			slog.WarnContext(ctx, "automation: scheduling postponed", "run_id", run.ID, "err", err)
		}
	}
	return nil
}
