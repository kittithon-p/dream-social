// Package plans holds the limits and feature switches of an installation that is run for others. It is off unless
// PLANS_ENABLED is set: a nil *Guard allows everything and runs no queries, so callers never have to ask.
package plans

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Limit keys. A limit that a plan does not name does not exist.
const (
	Brands         = "brands"
	SocialAccounts = "social_accounts"
	Members        = "members"                   // active members and open invitations
	ScheduledPosts = "scheduled_posts_per_month" // destinations by the month (UTC) they publish in
	Storage        = "storage_bytes"
	AIUSD          = "ai_usd_per_month"
	APICalls       = "api_calls_per_month" // requests of API keys and AI clients
	OwnWorkspaces  = "owned_free_workspaces"
)

// Feature switches. A feature is on unless the plan turns it off.
const (
	FeatureAI           = "ai"
	FeatureAutomation   = "automation"
	FeatureIntegrations = "integrations"
	FeatureAPI          = "api_access"
)

var (
	// LimitKeys and Features list every name a plan may use.
	LimitKeys = []string{Brands, SocialAccounts, Members, ScheduledPosts, Storage, AIUSD, APICalls, OwnWorkspaces}
	Features  = []string{FeatureAI, FeatureAutomation, FeatureIntegrations, FeatureAPI}
)

// Error codes (errors.codes in the web catalogue).
const (
	CodeLimit   = "plan_limit_reached"
	CodeFeature = "plan_feature_off"
)

// Guard answers what a workspace may do. A nil Guard means plans are off.
type Guard struct {
	// Default is the plan of workspaces the operator said nothing about; "" leaves them unlimited.
	Default string
	// Fallback is the plan of a subscription that ended; "" uses Default.
	Fallback string
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

func (g *Guard) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Month is the first day of the calendar month of t in UTC: the month of every monthly counter.
func Month(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func pgMonth(t time.Time) pgtype.Date { return pgtype.Date{Time: Month(t), Valid: true} }

// Source says why a workspace has its plan.
type Source string

// Sources.
const (
	SourceNone         Source = "none"
	SourceDefault      Source = "default"
	SourceOverride     Source = "operator"
	SourceSubscription Source = "subscription"
	SourceLapsed       Source = "lapsed"
)

// Plan is what applies to a workspace now. The zero value is unlimited.
type Plan struct {
	Code   string
	Name   string
	Source Source
	// Bulk marks an override given to every workspace that had none.
	Bulk     bool
	Limits   map[string]float64
	Features map[string]bool
}

// Limit returns the limit of key, if the plan has one.
func (p Plan) Limit(key string) (float64, bool) {
	v, ok := p.Limits[key]
	return v, ok
}

// Has reports whether a feature is available.
func (p Plan) Has(feature string) bool {
	v, ok := p.Features[feature]
	return !ok || v
}

// Paying reports whether somebody pays for or vouched for the workspace.
func (p Plan) Paying() bool {
	return (p.Source == SourceOverride && !p.Bulk) || p.Source == SourceSubscription
}

// active reports whether a subscription still gives its plan.
func active(s store.WorkspaceSubscription, now time.Time) bool {
	if s.PlanCode == nil {
		return false
	}
	switch s.Status {
	case "active", "trialing":
		return true
	case "past_due":
		return s.GraceUntil != nil && now.Before(*s.GraceUntil)
	}
	return false
}

// Effective is the operator's override, else the live subscription, else the fallback of a lapsed one, else the default.
func (g *Guard) Effective(ctx context.Context, q *store.Queries, workspaceID uuid.UUID) (Plan, error) {
	if g == nil {
		return Plan{Source: SourceNone}, nil
	}
	code, source, bulk := g.Default, SourceDefault, false
	override, err := q.PlanOverrideGet(ctx, workspaceID)
	switch {
	case err == nil:
		code, source, bulk = override.PlanCode, SourceOverride, override.Bulk
	case !db.IsNotFound(err):
		return Plan{}, err
	default:
		sub, err := q.PlanSubscriptionGet(ctx, workspaceID)
		switch {
		case err != nil && !db.IsNotFound(err):
			return Plan{}, err
		case err == nil && active(sub, g.now()):
			code, source = *sub.PlanCode, SourceSubscription
		case err == nil && sub.SubscriptionID != nil && g.Fallback != "":
			code, source = g.Fallback, SourceLapsed
		}
	}
	if code == "" {
		return Plan{Source: SourceNone}, nil
	}
	row, err := q.PlanGet(ctx, code)
	if db.IsNotFound(err) {
		// A configured default that does not exist must not silently mean "unlimited".
		return Plan{}, errors.New("plans: plan " + code + " is configured but not defined (api plans set)")
	}
	if err != nil {
		return Plan{}, err
	}
	p, err := fromRow(row, source)
	p.Bulk = bulk
	return p, err
}

func fromRow(row store.Plan, source Source) (Plan, error) {
	p := Plan{Code: row.Code, Name: row.Name, Source: source, Limits: map[string]float64{}, Features: map[string]bool{}}
	if err := json.Unmarshal(row.Limits, &p.Limits); err != nil {
		return p, err
	}
	return p, json.Unmarshal(row.Features, &p.Features)
}

// Used returns what a workspace uses of a limit now.
func (g *Guard) Used(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, key string) (float64, error) {
	var n int64
	var err error
	switch key {
	case Brands:
		n, err = q.PlanCountBrands(ctx, workspaceID)
	case SocialAccounts:
		n, err = q.PlanCountAccounts(ctx, workspaceID)
	case Members:
		var v int32
		v, err = q.PlanCountMembers(ctx, workspaceID)
		n = int64(v)
	case Storage:
		n, err = q.PlanStorageBytes(ctx, workspaceID)
	case AIUSD:
		n, err = q.PlanAIMicros(ctx, store.PlanAIMicrosParams{WorkspaceID: workspaceID, MonthStart: Month(g.now())})
		return float64(n) / 1e6, err
	case APICalls:
		n, err = q.PlanCalls(ctx, store.PlanCallsParams{WorkspaceID: workspaceID, Month: pgMonth(g.now())})
	case ScheduledPosts:
		rows, err := q.PlanScheduledByMonth(ctx, store.PlanScheduledByMonthParams{WorkspaceID: workspaceID, Moving: []uuid.UUID{}, Posts: []uuid.UUID{},
			FromTime: ptr(Month(g.now())), ToTime: ptr(Month(g.now()).AddDate(0, 1, 0))})
		if len(rows) == 0 {
			return 0, err
		}
		return float64(rows[0].Others), err
	}
	return float64(n), err
}

func ptr[T any](v T) *T { return &v }

func limitError(status int, key string, limit, used float64) *httpx.Error {
	return httpx.Coded(status, CodeLimit, map[string]any{"limit_key": key, "limit": limit, "used": math.Round(used*100) / 100})
}

// Check refuses to add `add` to what is used when that would pass the limit. Call it inside the transaction that does
// the adding, after any row locks: it serialises such transactions per workspace and limit. Without the limit it does
// nothing at all.
func (g *Guard) Check(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, key string, add float64) error {
	if g == nil {
		return nil
	}
	p, err := g.Effective(ctx, q, workspaceID)
	if err != nil {
		return err
	}
	limit, ok := p.Limit(key)
	if !ok {
		return nil
	}
	if err := q.PlanLock(ctx, workspaceID.String()+":"+key); err != nil {
		return err
	}
	used, err := g.Used(ctx, q, workspaceID, key)
	if err != nil {
		return err
	}
	if used+add > limit+1e-9 {
		return limitError(http.StatusForbidden, key, limit, used)
	}
	return nil
}

// Feature refuses a feature the plan turns off.
func (g *Guard) Feature(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, feature string) error {
	if g == nil {
		return nil
	}
	p, err := g.Effective(ctx, q, workspaceID)
	if err != nil || p.Has(feature) {
		return err
	}
	return httpx.Coded(http.StatusForbidden, CodeFeature, map[string]any{"feature": feature})
}

// Allowed is Feature for background work, which skips instead of failing.
func (g *Guard) Allowed(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, feature string) (bool, error) {
	err := g.Feature(ctx, q, workspaceID, feature)
	var he *httpx.Error
	if errors.As(err, &he) && he.Code == CodeFeature {
		return false, nil
	}
	return err == nil, err
}

// Slot is a destination about to get a publishing time.
type Slot struct {
	TargetID uuid.UUID
	PostID   uuid.UUID
	At       time.Time
}

// Scheduled checks the monthly limit before the slots are written. A month only refuses when it gets more than it has:
// moving a post within a month is free, also after a downgrade.
func (g *Guard) Scheduled(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, slots []Slot) error {
	if g == nil || len(slots) == 0 {
		return nil
	}
	p, err := g.Effective(ctx, q, workspaceID)
	if err != nil {
		return err
	}
	limit, ok := p.Limit(ScheduledPosts)
	if !ok {
		return nil
	}
	if err := q.PlanLock(ctx, workspaceID.String()+":"+ScheduledPosts); err != nil {
		return err
	}
	moving := make([]uuid.UUID, 0, len(slots))
	posts := make([]uuid.UUID, 0, len(slots))
	added := map[time.Time]int64{}
	for _, s := range slots {
		moving = append(moving, s.TargetID)
		posts = append(posts, s.PostID)
		added[Month(s.At)]++
	}
	months := make([]time.Time, 0, len(added))
	for m := range added {
		months = append(months, m)
	}
	slices.SortFunc(months, time.Time.Compare)
	rows, err := q.PlanScheduledByMonth(ctx, store.PlanScheduledByMonthParams{WorkspaceID: workspaceID, Moving: moving, Posts: posts,
		FromTime: ptr(months[0]), ToTime: ptr(months[len(months)-1].AddDate(0, 1, 0))})
	if err != nil {
		return err
	}
	for _, m := range months {
		var others, own int64
		for _, r := range rows {
			if r.Month.Time.Equal(m) {
				others, own = r.Others, r.Own
			}
		}
		if n := others + added[m]; float64(n) > limit && added[m] > own {
			return limitError(http.StatusForbidden, ScheduledPosts, limit, float64(others+own))
		}
	}
	return nil
}

// APICall admits and counts one request of an API key or AI client. Run it outside the request's transaction.
func (g *Guard) APICall(ctx context.Context, q *store.Queries, workspaceID uuid.UUID) error {
	if g == nil {
		return nil
	}
	p, err := g.Effective(ctx, q, workspaceID)
	if err != nil {
		return err
	}
	if !p.Has(FeatureAPI) {
		return httpx.Coded(http.StatusForbidden, CodeFeature, map[string]any{"feature": FeatureAPI})
	}
	limit, ok := p.Limit(APICalls)
	if !ok {
		return nil
	}
	n, err := q.PlanCountCall(ctx, store.PlanCountCallParams{WorkspaceID: workspaceID, Month: pgMonth(g.now())})
	if err != nil {
		return err
	}
	if float64(n) > limit {
		return limitError(http.StatusTooManyRequests, APICalls, limit, float64(n-1))
	}
	return nil
}

// NewWorkspace limits how many workspaces that nobody pays for one person may own; otherwise every limit could be
// multiplied by making more workspaces. Call it in the transaction that creates the workspace.
func (g *Guard) NewWorkspace(ctx context.Context, q *store.Queries, userID uuid.UUID) error {
	if g == nil || g.Default == "" {
		return nil
	}
	row, err := q.PlanGet(ctx, g.Default)
	if err != nil {
		return err
	}
	p, err := fromRow(row, SourceDefault)
	if err != nil {
		return err
	}
	limit, ok := p.Limit(OwnWorkspaces)
	if !ok {
		return nil
	}
	if err := q.PlanLock(ctx, userID.String()+":"+OwnWorkspaces); err != nil {
		return err
	}
	owned, err := q.PlanOwnedWorkspaces(ctx, userID)
	if err != nil {
		return err
	}
	free := 0
	for _, id := range owned {
		cur, err := g.Effective(ctx, q, id)
		if err != nil {
			return err
		}
		if !cur.Paying() {
			free++
		}
	}
	if float64(free+1) > limit {
		return limitError(http.StatusForbidden, OwnWorkspaces, limit, float64(free))
	}
	return nil
}

// FirstNotice reports whether this is the first time this month that the workspace ran into err, and therefore whether
// to tell someone. It is true for every other error.
func (g *Guard) FirstNotice(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, err error) (bool, error) {
	var he *httpx.Error
	if g == nil || !errors.As(err, &he) || (he.Code != CodeLimit && he.Code != CodeFeature) {
		return true, nil
	}
	key, _ := he.Params["limit_key"].(string)
	if key == "" {
		key, _ = he.Params["feature"].(string)
	}
	n, qerr := q.PlanNotice(ctx, store.PlanNoticeParams{WorkspaceID: workspaceID, LimitKey: key, Month: pgMonth(g.now())})
	return n > 0, qerr
}

// Lock takes the lock of a limit ahead of Check, for transactions that would otherwise lock rows after it. It does
// nothing without the limit.
func (g *Guard) Lock(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, key string) error {
	if g == nil {
		return nil
	}
	p, err := g.Effective(ctx, q, workspaceID)
	if err != nil {
		return err
	}
	if _, ok := p.Limit(key); !ok {
		return nil
	}
	return q.PlanLock(ctx, workspaceID.String()+":"+key)
}
