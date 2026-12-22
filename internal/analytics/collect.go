package analytics

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/pricing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Collection is deliberately gentle: it is strictly sequential, holds no transaction while it waits for a platform,
// keeps its own back-off and never writes anything publishing reads (account status, rate_limited_until, tokens).

const (
	// collectWindow is how long after publishing a post is asked for metrics.
	collectWindow = 30 * 24 * time.Hour
	// firstFetchAfter gives a platform time to list a new post.
	firstFetchAfter = time.Hour
	// Per tick.
	maxCallsPerTick    = 60
	maxCallsPerAccount = 10
	tickBudget         = 5 * time.Minute
	callTimeout        = 12 * time.Second
	// defaultDailyBudget caps the reads of one platform per UTC day, so publishing keeps its share of the quota.
	defaultDailyBudget = 500
	usageOperation     = "analytics"
)

// Credentials returns a usable credential for an account. Renewing a token belongs to the publishing engine's locked
// refresh (see SharedCredentials). It returns ErrTokenExpired when there is nothing usable.
type Credentials func(ctx context.Context, accountID uuid.UUID) (social.Credential, error)

// ErrTokenExpired means there is no usable token: expired and not renewable, or the account needs a reconnect.
var ErrTokenExpired = errors.New("analytics: no usable access token")

// CollectorOptions configures collection. The zero value collects nothing.
type CollectorOptions struct {
	// Enabled turns on calls to the real platforms.
	Enabled bool
	// PaidReads also collects from platforms that bill per read (X).
	PaidReads bool
	// CollectPinterest collects and keeps Pinterest numbers. Pinterest's guidelines forbid storing API data except
	// campaign analytics, so the operator has to decide that their use is covered.
	CollectPinterest bool
	// RetentionDays is how long snapshots are kept (0 means DefaultRetentionDays).
	RetentionDays int
	// SimulateMock fills mock accounts with invented numbers, stored with is_simulated=true.
	SimulateMock bool
	// DailyBudget overrides the daily call cap per provider.
	DailyBudget map[string]int
}

// Collector fetches metrics into the snapshot tables.
type Collector struct {
	Pool        *pgxpool.Pool
	Sources     map[string]Source
	Credentials Credentials
	Options     CollectorOptions
	Prices      pricing.Table // nil means pricing.Default()
	Log         *slog.Logger
	Now         func() time.Time
}

// CollectReport counts what one run did.
type CollectReport struct {
	Calls, Posts, Accounts, Failed int
}

func (c *Collector) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// cadence is how long to wait before asking about a post of this age again.
func cadence(age time.Duration) time.Duration {
	switch {
	case age < 24*time.Hour:
		return 6 * time.Hour
	case age < 9*24*time.Hour: // daily past day 7, which best-time analysis compares
		return 24 * time.Hour
	}
	return 72 * time.Hour
}

type job struct {
	kind      string // post | account
	provider  string
	simulated bool
	subject   uuid.UUID
	workspace uuid.UUID
	brand     uuid.UUID
	account   social.Account
	accountID uuid.UUID
	zone      string
	post      PostRef
	failures  int32
	misses    int32 // answers in a row that did not list the post
}

const codePostGone = "post_gone"

func misses(lastCode *string, failures int32) int32 {
	if lastCode != nil && *lastCode == codePostGone {
		return failures
	}
	return 0
}

// missWaits spreads the questions about a missing post over more than two days before giving up: an empty answer often
// only means the platform is still processing or reviewing the post.
var missWaits = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour, 24 * time.Hour}

// missSpan is the shortest time between the first miss and the one that gives up.
func missSpan() (total time.Duration) {
	for _, w := range missWaits {
		total += w
	}
	return total
}

func (c *Collector) accountAnswered(ctx context.Context, q *store.Queries, j job, since time.Time) bool {
	ok, err := q.AnlAccountAnswered(ctx, store.AnlAccountAnsweredParams{SocialAccountID: j.accountID, PostTargetID: j.subject, Since: since})
	if err != nil {
		c.warn(ctx, j, "state_unreadable", err)
	}
	return err == nil && ok
}

type outcome struct {
	next     time.Time
	failures int32
	code     string
	done     bool
}

// CollectDue fetches what is due, within the limits of one tick. The scheduler calls it under its advisory lock.
func (c *Collector) CollectDue(ctx context.Context) (CollectReport, error) {
	var rep CollectReport
	real, providers := c.providers()
	if len(providers) == 0 {
		return rep, nil
	}
	ctx, cancel := context.WithTimeout(ctx, tickBudget)
	defer cancel()
	q := store.New(c.Pool)
	now := c.now().UTC()
	paused, err := q.AnlPausedProviders(ctx, now)
	if err != nil {
		return rep, err
	}
	used, err := q.AnlCallsSince(ctx, now.Truncate(24*time.Hour))
	if err != nil {
		return rep, err
	}
	calls := map[string]int{}
	for _, u := range used {
		calls[u.Provider] = int(u.Calls)
	}
	stopped := map[string]bool{}
	for _, p := range paused {
		stopped[p] = true
	}
	exhausted := func(provider string) bool {
		budget, ok := c.Options.DailyBudget[provider]
		if !ok {
			budget = defaultDailyBudget
		}
		return real[provider] && calls[provider] >= budget
	}
	// A platform that cannot be asked is left out of the query, or its overdue rows would fill the batch.
	providers = slices.DeleteFunc(providers, func(p string) bool { return stopped[p] || exhausted(p) })
	jobs, err := c.due(ctx, q, now, providers)
	if err != nil {
		return rep, err
	}
	perAccount := map[uuid.UUID]int{}
	for _, j := range jobs {
		if rep.Calls >= maxCallsPerTick || ctx.Err() != nil {
			break
		}
		if stopped[j.provider] || perAccount[j.accountID] >= maxCallsPerAccount || exhausted(j.provider) {
			continue
		}
		out, called, limited := c.run(ctx, q, j, &rep)
		if called {
			rep.Calls++
			perAccount[j.accountID]++
			calls[j.provider]++
		}
		if limited != nil {
			stopped[j.provider] = true
			if err := q.AnlPauseProvider(context.WithoutCancel(ctx), store.AnlPauseProviderParams{Provider: j.provider, PausedUntil: *limited,
				Reason: out.code}); err != nil {
				return rep, err
			}
		}
		if err := q.AnlSaveState(context.WithoutCancel(ctx), store.AnlSaveStateParams{SubjectType: j.kind, SubjectID: j.subject,
			SocialAccountID: j.accountID, LastAttemptAt: now, NextAttemptAt: out.next, FailureCount: out.failures, LastErrorCode: optional(out.code),
			Done: out.done}); err != nil {
			return rep, err
		}
		if out.done && out.code == codePostGone {
			// The platform no longer has the post: its numbers go too.
			if err := q.AnlDeleteTargetSnapshots(context.WithoutCancel(ctx), j.subject); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

// providers lists what may be collected now; real marks those that call a platform.
func (c *Collector) providers() (map[string]bool, []string) {
	real := map[string]bool{}
	if c.Options.Enabled {
		for p := range c.Sources {
			if (p != social.X || c.Options.PaidReads) && (p != social.Pinterest || c.Options.CollectPinterest) {
				real[p] = true
			}
		}
	}
	list := slices.Collect(maps.Keys(real))
	if c.Options.SimulateMock {
		list = append(list, social.Mock)
	}
	slices.Sort(list)
	return real, list
}

// due returns the jobs that are due, accounts taking turns so that one busy account cannot starve the others.
func (c *Collector) due(ctx context.Context, q *store.Queries, now time.Time, providers []string) ([]job, error) {
	accounts, err := q.AnlDueAccounts(ctx, store.AnlDueAccountsParams{Now: now, Providers: providers, RowLimit: maxCallsPerTick})
	if err != nil {
		return nil, err
	}
	posts, err := q.AnlDuePosts(ctx, store.AnlDuePostsParams{Since: now.Add(-collectWindow), Until: now.Add(-firstFetchAfter), Now: now,
		Providers: providers, PerAccount: maxCallsPerAccount, RowLimit: 4 * maxCallsPerTick})
	if err != nil {
		return nil, err
	}
	if slices.Contains(providers, social.YouTube) {
		rechecks, err := q.AnlDueRechecks(ctx, store.AnlDueRechecksParams{PublishedBefore: now.Add(-collectWindow), Now: now,
			VerifiedBefore: now.Add(-youTubeRecheckAfter), RowLimit: maxCallsPerAccount})
		if err != nil {
			return nil, err
		}
		for _, r := range rechecks {
			posts = append(posts, store.AnlDuePostsRow(r))
		}
	}
	queues := map[uuid.UUID][]job{}
	var order []uuid.UUID
	add := func(j job) {
		if _, ok := queues[j.accountID]; !ok {
			order = append(order, j.accountID)
		}
		j.simulated = j.provider == social.Mock
		queues[j.accountID] = append(queues[j.accountID], j)
	}
	for _, p := range posts {
		if p.PublishedAt == nil || p.ExternalPostID == nil {
			continue
		}
		add(job{kind: "post", provider: p.Provider, subject: p.ID, workspace: p.WorkspaceID, brand: p.BrandID, accountID: p.SocialAccountID,
			account: account(p.SocialAccountID, p.ExternalAccountID, p.InstanceUrl, p.Username), zone: p.BrandTimezone,
			post: PostRef{ExternalID: *p.ExternalPostID, PublishedAt: *p.PublishedAt}, failures: p.FailureCount,
			misses: misses(p.LastErrorCode, p.FailureCount)})
	}
	for _, a := range accounts {
		add(job{kind: "account", provider: a.Provider, subject: a.ID, workspace: a.WorkspaceID, brand: a.BrandID, accountID: a.ID,
			account: account(a.ID, a.ExternalAccountID, a.InstanceUrl, a.Username), zone: a.BrandTimezone, failures: a.FailureCount})
	}
	var out []job
	for round := 0; ; round++ {
		added := false
		for _, id := range order {
			if round < len(queues[id]) {
				out, added = append(out, queues[id][round]), true
			}
		}
		if !added {
			return out, nil
		}
	}
}

func account(id uuid.UUID, external string, instance, username *string) social.Account {
	a := social.Account{ID: id.String(), ExternalAccountID: external}
	if instance != nil {
		a.InstanceURL = *instance
	}
	if username != nil {
		a.Username = *username
	}
	return a
}

// run performs one job. called says whether a platform was asked; limited is set when the platform must be left alone.
func (c *Collector) run(ctx context.Context, q *store.Queries, j job, rep *CollectReport) (out outcome, called bool, limited *time.Time) {
	now := c.now().UTC()
	interval := 24 * time.Hour
	if j.kind == "post" {
		interval = cadence(now.Sub(j.post.PublishedAt))
	}
	out = outcome{next: now.Add(interval)}
	fail := func(code string, wait time.Duration) {
		rep.Failed++
		out.code, out.failures, out.next = code, j.failures+1, now.Add(wait)
	}
	source := c.Sources[j.provider]
	var cred social.Credential
	if j.simulated {
		source = simulated{now: now}
	} else {
		var err error
		if cred, err = c.Credentials(ctx, j.accountID); errors.Is(err, ErrTokenExpired) {
			fail("token_expired", 6*time.Hour)
			return out, false, nil
		} else if err != nil {
			c.warn(ctx, j, "credential_unavailable", err)
			fail("credential_unavailable", 24*time.Hour)
			return out, false, nil
		}
	}
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var (
		post  Metrics
		acct  AccountMetrics
		err   error
		empty bool
	)
	if j.kind == "post" {
		post, err = source.Post(callCtx, cred, j.account, j.post)
		empty = post.empty()
	} else {
		acct, err = source.Account(callCtx, cred, j.account)
		empty = acct.empty()
	}
	// A platform without an endpoint answers without any request.
	called = !errors.Is(err, ErrNoMetrics)
	if called && !j.simulated {
		c.recordUsage(ctx, q, j, err, now)
	}
	// missing records one answer that did not list the post. Giving up also deletes its numbers, so it additionally
	// needs real data from the same account since the first miss.
	missing := func() {
		if int(j.misses) >= len(missWaits) && c.accountAnswered(ctx, q, j, now.Add(-missSpan())) {
			out.done, out.code, out.failures = true, codePostGone, j.misses+1
			return
		}
		rep.Failed++
		out.code, out.failures, out.next = codePostGone, j.misses+1, now.Add(missWaits[min(int(j.misses), len(missWaits)-1)])
	}
	var se *social.Error
	switch {
	case err == nil:
		if empty {
			// The post was seen, which is what YouTube's 30-day verification asks for.
			if j.kind == "post" {
				if err := q.AnlTouchSnapshots(context.WithoutCancel(ctx), store.AnlTouchSnapshotsParams{FetchedAt: now, PostTargetID: j.subject}); err != nil {
					c.warn(ctx, j, "save_failed", err)
				}
			}
			return out, called, nil
		}
		if err := c.save(context.WithoutCancel(ctx), q, j, post, acct, now); err != nil {
			c.warn(ctx, j, "save_failed", err)
			fail("save_failed", time.Hour)
		} else if j.kind == "post" {
			rep.Posts++
		} else {
			rep.Accounts++
		}
	case errors.Is(err, ErrNoMetrics):
		out.done = j.kind == "post"
		out.code = "no_metrics"
	case errors.Is(err, ErrPostGone):
		missing()
	case errors.As(err, &se):
		c.warn(ctx, j, se.Code, err)
		switch {
		case isQuota(se):
			until := quotaReset(j.provider, se, now)
			fail("rate_limited", until.Sub(now))
			return out, called, &until
		case se.Kind == social.AuthExpired:
			fail("auth_expired", 6*time.Hour)
		case se.Kind == social.Permanent:
			// Missing permission or scope, or a metric the platform withdrew. The account's status is not touched.
			fail(se.Code, 24*time.Hour)
		default:
			fail(se.Code, backoff(j.failures))
		}
	default:
		c.warn(ctx, j, "fetch_failed", err)
		fail("fetch_failed", backoff(j.failures))
	}
	return out, called, nil
}

func backoff(failures int32) time.Duration {
	return min(time.Hour<<min(failures, 5), 24*time.Hour)
}

func isQuota(e *social.Error) bool {
	return e.Kind == social.RateLimited || e.HTTPStatus == 429 || strings.Contains(strings.ToLower(e.Code+" "+e.Message), "quota")
}

// quotaReset is when a platform may be asked again.
func quotaReset(provider string, e *social.Error, now time.Time) time.Time {
	if provider == social.YouTube && strings.Contains(strings.ToLower(e.Code+" "+e.Message), "quota") {
		// The daily YouTube quota resets at midnight Pacific time.
		loc, err := time.LoadLocation("America/Los_Angeles")
		if err == nil {
			y, m, d := now.In(loc).Date()
			return time.Date(y, m, d+1, 0, 5, 0, 0, loc).UTC()
		}
		return now.Add(24 * time.Hour)
	}
	return now.Add(max(e.RetryAfter, time.Hour))
}

func (c *Collector) warn(ctx context.Context, j job, code string, err error) {
	if c.Log != nil {
		c.Log.WarnContext(ctx, "analytics fetch failed", "provider", j.provider, "kind", j.kind, "subject", j.subject, "code", code, "error", err)
	}
}

func (c *Collector) recordUsage(ctx context.Context, q *store.Queries, j job, callErr error, now time.Time) {
	status := int32(200)
	var se *social.Error
	if errors.As(callErr, &se) {
		status = int32(se.HTTPStatus) //nolint:gosec // G115: HTTP status
	}
	var st *int32
	if status > 0 {
		st = &status
	}
	// A read is priced only where the platform publishes a price; elsewhere the cost stays unknown.
	prices := c.Prices
	if prices == nil {
		prices = pricing.Default()
	}
	cost := prices.Cost(j.provider, "read", 1)
	if err := q.AnlInsertAPIUsage(context.WithoutCancel(ctx), store.AnlInsertAPIUsageParams{WorkspaceID: j.workspace, BrandID: &j.brand,
		SocialAccountID: &j.accountID, Provider: j.provider, Operation: usageOperation, Units: 1, CostUsdMicros: cost, HttpStatus: st, OccurredAt: now}); err != nil {
		c.warn(ctx, j, "usage_not_recorded", err)
	}
}

// metricDate is the calendar day of now in the brand's time zone.
func metricDate(now time.Time, zone string) pgtype.Date {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	y, m, d := now.In(loc).Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func (c *Collector) save(ctx context.Context, q *store.Queries, j job, m Metrics, a AccountMetrics, now time.Time) error {
	day := metricDate(now, j.zone)
	if j.kind == "post" {
		return q.AnlUpsertPostSnapshot(ctx, store.AnlUpsertPostSnapshotParams{WorkspaceID: j.workspace, BrandID: j.brand, PostTargetID: j.subject,
			SocialAccountID: j.accountID, MetricDate: day, Impressions: m.Impressions, Reach: m.Reach, Views: m.Views, Likes: m.Likes,
			Comments: m.Comments, Shares: m.Shares, Saves: m.Saves, LinkClicks: m.LinkClicks, VideoViews: m.VideoViews, WatchTimeMs: m.WatchTimeMs,
			Engagements: m.Engagements, FetchedAt: now, IsSimulated: j.simulated})
	}
	var delta *int64
	if a.Followers != nil {
		prev, err := q.AnlPreviousFollowers(ctx, store.AnlPreviousFollowersParams{SocialAccountID: j.accountID, MetricDate: day, IsSimulated: j.simulated})
		if err == nil && prev != nil {
			v := *a.Followers - *prev
			delta = &v
		}
	}
	return q.AnlUpsertAccountSnapshot(ctx, store.AnlUpsertAccountSnapshotParams{WorkspaceID: j.workspace, BrandID: j.brand, SocialAccountID: j.accountID,
		MetricDate: day, Followers: a.Followers, FollowerDelta: delta, Reach: a.Reach, Impressions: a.Impressions, ProfileViews: a.ProfileViews,
		FetchedAt: now, IsSimulated: j.simulated})
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// simulated invents stable numbers for mock accounts, for demos and tests. Its rows are flagged is_simulated.
type simulated struct{ now time.Time }

func (s simulated) number(id string, scale uint32) *int64 {
	h := fnv.New32a()
	_, _ = fmt.Fprint(h, id)
	v := int64(h.Sum32()%scale) + 1
	return &v
}

func (s simulated) Post(_ context.Context, _ social.Credential, _ social.Account, p PostRef) (Metrics, error) {
	days := int64(min(s.now.Sub(p.PublishedAt)/(24*time.Hour), 7)) + 1
	grow := func(v *int64) *int64 { n := *v * days; return &n }
	return Metrics{Reach: grow(s.number(p.ExternalID+"r", 400)), Likes: grow(s.number(p.ExternalID+"l", 40)),
		Comments: grow(s.number(p.ExternalID+"c", 8)), Shares: grow(s.number(p.ExternalID+"s", 5))}, nil
}

func (s simulated) Account(_ context.Context, _ social.Credential, a social.Account) (AccountMetrics, error) {
	return AccountMetrics{Followers: s.number(a.ExternalAccountID, 5000)}, nil
}
