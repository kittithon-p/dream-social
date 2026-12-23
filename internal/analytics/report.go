package analytics

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Snapshot values are cumulative. A period report is the last value up to the end of the period minus the last value
// before it; a post published inside the period starts at zero; without a baseline the value is unknown (N/A). A value
// no platform reported is nil, never zero.

// MetricNames are the post metrics, in column order.
var MetricNames = []string{"impressions", "reach", "views", "likes", "comments", "shares", "saves", "link_clicks", "video_views", "watch_time_ms", "engagements"}

const (
	mImpressions = iota
	mReach
	mViews
	mLikes
	mComments
	mShares
	mSaves
	mLinkClicks
	mVideoViews
	mWatchTime
	mEngagements
	metricCount
)

type values [metricCount]*int64

// Values maps metric name to value; null is N/A.
type Values map[string]*int64

func (v values) named() Values {
	out := make(Values, metricCount)
	for i, n := range MetricNames {
		out[n] = v[i]
	}
	return out
}

// engagement is the platform's total when it gives one, else the sum of the interactions it reports.
func engagement(v values) *int64 {
	if v[mEngagements] != nil {
		return v[mEngagements]
	}
	return sum(v[mLikes], v[mComments], v[mShares], v[mSaves])
}

// Filter selects what a report covers. From and To are calendar days (inclusive) in each brand's time zone.
type Filter struct {
	WorkspaceID uuid.UUID
	Brands      []uuid.UUID // nil = every brand of the workspace
	AccountID   uuid.UUID
	Provider    string
	PostID      uuid.UUID
	From, To    time.Time
	// Simulated reports the invented numbers of mock accounts instead of real ones: they are never mixed.
	Simulated bool
}

// Post is one published post on one account with its numbers in the period.
type Post struct {
	TargetID     uuid.UUID  `json:"target_id"`
	PostID       uuid.UUID  `json:"post_id"`
	BrandID      uuid.UUID  `json:"brand_id"`
	BrandName    string     `json:"brand_name"`
	AccountID    uuid.UUID  `json:"social_account_id"`
	AccountName  string     `json:"account_name"`
	Provider     string     `json:"provider"`
	Format       string     `json:"content_format"`
	CampaignID   *uuid.UUID `json:"campaign_id"`
	CampaignName *string    `json:"campaign_name"`
	Title        string     `json:"title"`
	URL          *string    `json:"external_url"`
	PublishedAt  time.Time  `json:"published_at"`
	// AsOf is the date of the newest numbers; collection stops 30 days after publishing.
	AsOf    string `json:"as_of,omitempty"`
	Metrics Values `json:"metrics"`
	// ToDate marks numbers that are the platform's own counts to date instead of the change in the period.
	ToDate bool `json:"counts_to_date,omitempty"`

	zone        string
	period      values
	history     []snapshot
	unreliable  bool // published time recorded by reconcile or by hand
	hasTotal    bool // the platform itself reports an engagement total
	hasSnapshot bool
}

type snapshot struct {
	day time.Time
	v   values
}

// Reports answers analytics questions from the snapshot tables.
type Reports struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
	// YouTubeApproved says the operator has YouTube's permission for derived metrics. Without it YouTube posts show only
	// the counts YouTube reports: no computed engagements, no period differences, and they stay out of totals,
	// comparisons, rankings and best times.
	YouTubeApproved bool
	// FontDir holds fonts for PDF exports in scripts the built-in font lacks (ANALYTICS_FONT_DIR); may be empty.
	FontDir string
}

// excluded lists the platforms left out of anything that combines or derives numbers.
func (r *Reports) excluded() []string {
	if r.YouTubeApproved {
		return []string{}
	}
	return []string{social.YouTube}
}

// scoped is r with the YouTube approval as it is for one workspace: the approval belongs to the app each account was
// connected with, and one account without it keeps YouTube out of combined numbers.
func (r *Reports) scoped(ctx context.Context, workspaceID uuid.UUID) (*Reports, error) {
	if r.Pool == nil {
		return r, nil
	}
	n, err := store.New(r.Pool).CountYouTubeWithoutApproval(ctx, store.CountYouTubeWithoutApprovalParams{WorkspaceID: workspaceID, EnvironmentApproved: r.YouTubeApproved})
	if err != nil {
		return nil, err
	}
	c := *r
	c.YouTubeApproved = n == 0
	return &c, nil
}

func (r *Reports) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

var locations sync.Map // zone name -> *time.Location

// location is time.LoadLocation, kept: it reads the time zone database on every call, and a report asks several times
// per post. An unknown zone counts as UTC.
func location(zone string) *time.Location {
	if loc, ok := locations.Load(zone); ok {
		return loc.(*time.Location)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC // not kept: callers only pass zones that are stored with a brand
	}
	locations.Store(zone, loc)
	return loc
}

func day(t time.Time, zone string) time.Time {
	y, m, d := t.In(location(zone)).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// load returns the targets published between since and the end of the period, with their snapshots up to To.
func (r *Reports) load(ctx context.Context, f Filter, since time.Time) ([]*Post, error) {
	out, byID, ids, err := r.targets(ctx, f, since)
	if err != nil {
		return nil, err
	}
	return out, r.history(ctx, f, byID, ids)
}

// targets returns the published targets between since and the end of the period, without numbers.
func (r *Reports) targets(ctx context.Context, f Filter, since time.Time) ([]*Post, map[uuid.UUID]*Post, []uuid.UUID, error) {
	var account, post *uuid.UUID
	if f.AccountID != uuid.Nil {
		account = &f.AccountID
	}
	if f.PostID != uuid.Nil {
		post = &f.PostID
	}
	// Two days of slack cover every time zone; the exact day is checked below.
	rows, err := r.Pool.Query(ctx, `
SELECT pt.id, pt.post_id, pt.brand_id, b.name, pt.social_account_id, a.display_name, pt.provider, pt.content_format, p.campaign_id, c.name, p.title,
  pt.external_url, pt.published_at, b.timezone,
  EXISTS (SELECT 1 FROM publishing_jobs j JOIN publishing_attempts t ON t.publishing_job_id = j.id
          WHERE j.post_target_id = pt.id AND t.outcome IN ('reconciled_published', 'resolved_manually'))
FROM post_targets pt
JOIN posts p ON p.id = pt.post_id
JOIN brands b ON b.id = pt.brand_id
JOIN social_accounts a ON a.id = pt.social_account_id
LEFT JOIN campaigns c ON c.id = p.campaign_id
WHERE pt.workspace_id = $1 AND pt.status = 'PUBLISHED' AND pt.published_at >= $2 AND pt.published_at < $3
  AND ($4::uuid[] IS NULL OR pt.brand_id = ANY($4)) AND ($5::uuid IS NULL OR pt.social_account_id = $5)
  AND ($6 = '' OR pt.provider = $6) AND ($7::uuid IS NULL OR pt.post_id = $7) AND (pt.provider = 'mock') = $8
ORDER BY pt.published_at DESC, pt.id`,
		f.WorkspaceID, since.AddDate(0, 0, -2), f.To.AddDate(0, 0, 2), f.Brands, account, f.Provider, post, f.Simulated)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	var out []*Post
	byID := map[uuid.UUID]*Post{}
	var ids []uuid.UUID
	for rows.Next() {
		p := &Post{}
		if err := rows.Scan(&p.TargetID, &p.PostID, &p.BrandID, &p.BrandName, &p.AccountID, &p.AccountName, &p.Provider, &p.Format, &p.CampaignID,
			&p.CampaignName, &p.Title, &p.URL, &p.PublishedAt, &p.zone, &p.unreliable); err != nil {
			return nil, nil, nil, err
		}
		if day(p.PublishedAt, p.zone).After(f.To) {
			continue
		}
		p.ToDate = slices.Contains(r.excluded(), p.Provider)
		out = append(out, p)
		byID[p.TargetID], ids = p, append(ids, p.TargetID)
	}
	return out, byID, ids, rows.Err()
}

// history reads every snapshot of the targets, for reports that need more than the ends of a period.
func (r *Reports) history(ctx context.Context, f Filter, byID map[uuid.UUID]*Post, ids []uuid.UUID) error {
	snaps, err := r.Pool.Query(ctx, `
SELECT post_target_id, metric_date, impressions, reach, views, likes, comments, shares, saves, link_clicks, video_views, watch_time_ms, engagements
FROM analytics_snapshots WHERE workspace_id = $1 AND post_target_id = ANY($2) AND metric_date <= $3 AND is_simulated = $4
ORDER BY metric_date`, f.WorkspaceID, ids, f.To, f.Simulated)
	if err != nil {
		return err
	}
	defer snaps.Close()
	for snaps.Next() {
		var (
			id uuid.UUID
			s  snapshot
		)
		if err := snaps.Scan(&id, &s.day, &s.v[0], &s.v[1], &s.v[2], &s.v[3], &s.v[4], &s.v[5], &s.v[6], &s.v[7], &s.v[8], &s.v[9], &s.v[10]); err != nil {
			return err
		}
		if s.v[mEngagements] != nil {
			byID[id].hasTotal = true
		}
		if !byID[id].ToDate {
			s.v[mEngagements] = engagement(s.v)
		}
		byID[id].history = append(byID[id].history, s)
	}
	return snaps.Err()
}

// inPeriod computes each metric's change over [from, to] from the history of the target.
func (p *Post) inPeriod(from time.Time) {
	var base, end values
	for _, s := range p.history {
		for i, v := range s.v {
			if v == nil {
				continue
			}
			if s.day.Before(from) {
				base[i] = v
			}
			end[i] = v
		}
	}
	var last time.Time
	if n := len(p.history); n > 0 {
		last = p.history[n-1].day
	}
	p.setPeriod(from, base, end, last)
}

// setPeriod takes the last value of each metric before the period (base) and up to its end, and the day of the newest
// snapshot (zero when there is none).
func (p *Post) setPeriod(from time.Time, base, end values, last time.Time) {
	publishedInside := !day(p.PublishedAt, p.zone).Before(from)
	for i := range metricCount {
		b := base[i]
		if publishedInside || p.ToDate {
			zero := int64(0)
			b = &zero
		}
		if end[i] != nil && b != nil {
			d := *end[i] - *b // negative when likes were taken back: shown as it is
			p.period[i] = &d
		}
	}
	if !last.IsZero() {
		p.hasSnapshot, p.AsOf = true, last.Format(time.DateOnly)
	}
	p.Metrics = p.period.named()
}

// endsQuery has one row per target: the newest day, whether the platform ever gave an engagement total, and for every
// metric (then for the engagements added up from the interactions) the last value up to To and the last one before From.
// The database does this because a year of one workspace is hundreds of thousands of snapshots.
var endsQuery = func() string {
	var q strings.Builder
	q.WriteString("SELECT post_target_id, max(metric_date), bool_or(engagements IS NOT NULL)")
	// max over (day, value) pairs is the value of the newest day that has one.
	for _, m := range append(slices.Clone(MetricNames), "computed") {
		fmt.Fprintf(&q, ",\n (max(ARRAY[day, %[1]s]) FILTER (WHERE %[1]s IS NOT NULL))[2]", m)
		fmt.Fprintf(&q, ",\n (max(ARRAY[day, %[1]s]) FILTER (WHERE %[1]s IS NOT NULL AND metric_date < $5))[2]", m)
	}
	q.WriteString(`
FROM (SELECT *, (metric_date - DATE '2000-01-01')::bigint AS day,
    COALESCE(engagements, CASE WHEN num_nonnulls(likes, comments, shares, saves) > 0
      THEN COALESCE(likes, 0) + COALESCE(comments, 0) + COALESCE(shares, 0) + COALESCE(saves, 0) END) AS computed
  FROM analytics_snapshots
  WHERE workspace_id = $1 AND post_target_id = ANY($2) AND metric_date <= $3 AND is_simulated = $4) s
GROUP BY post_target_id`)
	return q.String()
}()

// Posts returns the published posts of the filter with their numbers in the period.
func (r *Reports) Posts(ctx context.Context, f Filter) ([]*Post, error) {
	// Numbers only change for 30 days after publishing, so older posts add nothing to the period.
	posts, byID, ids, err := r.targets(ctx, f, f.From.Add(-collectWindow-24*time.Hour))
	if err != nil {
		return nil, err
	}
	rows, err := r.Pool.Query(ctx, endsQuery, f.WorkspaceID, ids, f.To, f.Simulated, f.From)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var (
		id           uuid.UUID
		last         time.Time
		hasTotal     bool
		end, base    values
		computedEnd  *int64
		computedBase *int64
	)
	dest := []any{&id, &last, &hasTotal}
	for i := range metricCount {
		dest = append(dest, &end[i], &base[i])
	}
	dest = append(dest, &computedEnd, &computedBase)
	done := map[uuid.UUID]bool{}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		p := byID[id]
		p.hasTotal = hasTotal
		// Counts of a platform that forbids derived numbers stay as it reports them.
		if !p.ToDate {
			end[mEngagements], base[mEngagements] = computedEnd, computedBase
		}
		p.setPeriod(f.From, base, end, last)
		done[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, p := range posts {
		if !done[p.TargetID] {
			p.setPeriod(f.From, values{}, values{}, time.Time{})
		}
	}
	return posts, nil
}

// PostNumbers returns every account's cumulative numbers of one post.
func (r *Reports) PostNumbers(ctx context.Context, f Filter) ([]*Post, error) {
	// Every zone's today is at most one day ahead of UTC.
	f.To = day(r.now(), scheduling.DefaultTimezone).AddDate(0, 0, 1)
	posts, err := r.load(ctx, f, time.Unix(0, 0).UTC())
	if err != nil {
		return nil, err
	}
	for _, p := range posts {
		p.inPeriod(time.Time{}) // every post was published "inside": totals
	}
	return posts, nil
}

// Summary adds up posts. Posts counts those with numbers in the period or published in it; PostsPublished only the
// latter. Reporting says for how many post targets each metric was known.
type Summary struct {
	Key       string         `json:"key,omitempty"`
	Name      string         `json:"name,omitempty"`
	Posts     int            `json:"posts"`
	Published int            `json:"posts_published"`
	Metrics   Values         `json:"metrics"`
	Reporting map[string]int `json:"reporting"`
	total     values
	seen      map[uuid.UUID]bool
	published map[uuid.UUID]bool
	from      time.Time
}

func (s *Summary) add(p *Post) {
	if s.seen == nil {
		s.seen, s.published, s.Reporting = map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, map[string]int{}
	}
	if !day(p.PublishedAt, p.zone).Before(s.from) {
		s.published[p.PostID] = true
		s.Published = len(s.published)
	}
	s.seen[p.PostID] = true
	s.Posts = len(s.seen)
	for i := range metricCount {
		if p.period[i] != nil {
			s.total[i] = sum(s.total[i], p.period[i])
			s.Reporting[MetricNames[i]]++
		}
	}
	s.Metrics = s.total.named()
}

// Overview totals the period.
func (r *Reports) Overview(ctx context.Context, f Filter) (Summary, error) {
	posts, err := r.Posts(ctx, f)
	if err != nil {
		return Summary{}, err
	}
	s := Summary{Metrics: values{}.named(), from: f.From}
	for _, p := range posts {
		if !p.ToDate && (p.hasSnapshot || !day(p.PublishedAt, p.zone).Before(f.From)) {
			s.add(p)
		}
	}
	if s.Reporting == nil {
		s.Reporting = map[string]int{}
	}
	return s, nil
}

// Compare groups the period by "platform", "brand", "campaign" or "account", biggest engagement first.
func (r *Reports) Compare(ctx context.Context, f Filter, by string) ([]Summary, error) {
	posts, err := r.Posts(ctx, f)
	if err != nil {
		return nil, err
	}
	groups := map[string]*Summary{}
	for _, p := range posts {
		if p.ToDate || (!p.hasSnapshot && day(p.PublishedAt, p.zone).Before(f.From)) {
			continue
		}
		key, name := p.Provider, p.Provider
		switch by {
		case "brand":
			key, name = p.BrandID.String(), p.BrandName
		case "account":
			key, name = p.AccountID.String(), p.AccountName
		case "campaign":
			key, name = "", ""
			if p.CampaignID != nil && p.CampaignName != nil {
				key, name = p.CampaignID.String(), *p.CampaignName
			}
		}
		g, ok := groups[key]
		if !ok {
			g = &Summary{Key: key, Name: name, from: f.From}
			groups[key] = g
		}
		g.add(p)
	}
	out := make([]Summary, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b Summary) int {
		return cmp.Or(compareNil(b.total[mEngagements], a.total[mEngagements]), cmp.Compare(a.Name, b.Name))
	})
	return out, nil
}

func isMetric(name string) bool { return slices.Contains(MetricNames, name) }

func nonNil(p []*Post) []*Post {
	if p == nil {
		return []*Post{}
	}
	return p
}

// compareNil orders unknown values below every number.
func compareNil(a, b *int64) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	}
	return cmp.Compare(*a, *b)
}

// Top returns the posts with the highest value of metric; posts without the value are left out.
func (r *Reports) Top(ctx context.Context, f Filter, metric string, limit int) ([]*Post, error) {
	i := slices.Index(MetricNames, metric)
	if i < 0 {
		i = mEngagements
	}
	posts, err := r.Posts(ctx, f)
	if err != nil {
		return nil, err
	}
	posts = slices.DeleteFunc(posts, func(p *Post) bool { return p.ToDate || p.period[i] == nil })
	slices.SortStableFunc(posts, func(a, b *Post) int { return compareNil(b.period[i], a.period[i]) })
	return posts[:min(limit, len(posts))], nil
}

// AccountDay is one account's numbers on one day.
type AccountDay struct {
	AccountID     uuid.UUID `json:"social_account_id"`
	AccountName   string    `json:"account_name"`
	Provider      string    `json:"provider"`
	Date          string    `json:"date"`
	Followers     *int64    `json:"followers"`
	FollowerDelta *int64    `json:"follower_delta"`
	Reach         *int64    `json:"reach"`
	Impressions   *int64    `json:"impressions"`
	ProfileViews  *int64    `json:"profile_views"`
}

// Accounts returns the daily account numbers of the period.
func (r *Reports) Accounts(ctx context.Context, f Filter) ([]AccountDay, error) {
	var account *uuid.UUID
	if f.AccountID != uuid.Nil {
		account = &f.AccountID
	}
	rows, err := r.Pool.Query(ctx, `
SELECT s.social_account_id, a.display_name, a.provider, s.metric_date, s.followers, s.follower_delta, s.reach, s.impressions, s.profile_views
FROM account_analytics_snapshots s JOIN social_accounts a ON a.id = s.social_account_id
WHERE s.workspace_id = $1 AND s.metric_date BETWEEN $2 AND $3 AND s.is_simulated = $4
  AND ($5::uuid[] IS NULL OR s.brand_id = ANY($5)) AND ($6::uuid IS NULL OR s.social_account_id = $6)
ORDER BY a.display_name, s.social_account_id, s.metric_date`, f.WorkspaceID, f.From, f.To, f.Simulated, f.Brands, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccountDay{}
	for rows.Next() {
		var (
			d    AccountDay
			date time.Time
		)
		if err := rows.Scan(&d.AccountID, &d.AccountName, &d.Provider, &date, &d.Followers, &d.FollowerDelta, &d.Reach, &d.Impressions, &d.ProfileViews); err != nil {
			return nil, err
		}
		d.Date = date.Format(time.DateOnly)
		out = append(out, d)
	}
	return out, rows.Err()
}

// UsageLine is the API use of one platform in a month. CostUSD is computed from list prices, not from the platform's
// bill, and is nil when no price is published.
type UsageLine struct {
	Month     string   `json:"month"`
	Provider  string   `json:"provider"`
	Operation string   `json:"operation"`
	Units     int64    `json:"units"`
	CostUSD   *float64 `json:"cost_usd"`
}

// Usage lists the recorded API calls: analytics reads and the calls publishing records.
func (r *Reports) Usage(ctx context.Context, f Filter) ([]UsageLine, error) {
	rows, err := r.Pool.Query(ctx, `
SELECT to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM') AS month, provider, operation, sum(units)::bigint, sum(cost_usd_micros)::bigint
FROM api_usage WHERE workspace_id = $1 AND occurred_at >= $2 AND occurred_at < $3 AND ($4::uuid[] IS NULL OR brand_id = ANY($4))
GROUP BY 1, 2, 3
ORDER BY 1 DESC, 2, 3`, f.WorkspaceID, f.From, f.To.AddDate(0, 0, 1), f.Brands)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UsageLine{}
	for rows.Next() {
		var (
			l      UsageLine
			micros *int64
		)
		if err := rows.Scan(&l.Month, &l.Provider, &l.Operation, &l.Units, &micros); err != nil {
			return nil, err
		}
		if micros != nil {
			usd := float64(*micros) / 1e6
			l.CostUSD = &usd
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
