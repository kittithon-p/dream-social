package httpapi

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
)

// The states of AffectedPost; a post that just goes out at its time has none.
const (
	statePaused           = "paused"
	stateAwaitingApproval = "awaiting_approval"
)

// comingPost is one post on one account at a time still to come: a scheduled post, or a time of a repeating post that
// has yet to be scheduled.
type comingPost struct {
	AffectedPost
	occurrence uuid.UUID // of the series; zero for a scheduled post
	spared     bool      // the time of the series is not held to the periods
}

// beforePeriods reads what is planned for the brand and which of it the periods in force cover, before they change.
// It holds back whoever makes a series or a post of one until the new periods are saved, so that no time is missed.
func (a *API) beforePeriods(ctx context.Context, q *store.Queries, b store.Brand) ([]comingPost, []bool, error) {
	// The lock of creating a series comes first: a series that is being created is not there to be locked yet.
	if err := q.LockSeriesCreation(ctx, b.ID.String()); err != nil {
		return nil, nil, err
	}
	if _, err := q.LockBrandSeries(ctx, store.LockBrandSeriesParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID}); err != nil {
		return nil, nil, err
	}
	targets, err := q.ListBrandScheduledTargets(ctx, store.ListBrandScheduledTargetsParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID})
	if err != nil {
		return nil, nil, err
	}
	occurrences, err := q.ListBrandComingOccurrences(ctx, store.ListBrandComingOccurrencesParams{WorkspaceID: b.WorkspaceID, BrandID: b.ID})
	if err != nil {
		return nil, nil, err
	}
	items := make([]comingPost, 0, len(targets)+len(occurrences))
	for _, t := range targets {
		if t.ScheduledAt != nil {
			p := AffectedPost{PostID: t.PostID, SocialAccountID: t.SocialAccountID, Title: t.Title, ScheduledAt: *t.ScheduledAt}
			if t.Status == "PAUSED" {
				p.State = statePaused
			}
			items = append(items, comingPost{AffectedPost: p})
		}
	}
	for _, o := range occurrences {
		p := AffectedPost{PostID: o.PostID, SocialAccountID: o.SocialAccountID, Title: o.Title, ScheduledAt: o.DueAt}
		switch {
		case o.State == "planned":
			// No copy of it is made while the series is paused.
			p.SeriesID = &o.SeriesID
			if o.SeriesState == "paused" {
				p.State = statePaused
			}
		// A copy that waits is scheduled once approved, also while its series is paused.
		case o.PostStatus != "APPROVED":
			p.State = stateAwaitingApproval
		}
		items = append(items, comingPost{AffectedPost: p, occurrence: o.ID, spared: o.IgnorePeriods})
	}
	closed, err := a.closed(ctx, q, b.ID, items)
	return items, closed, err
}

// closed says of each item whether the periods in force cover its time.
func (a *API) closed(ctx context.Context, q *store.Queries, brandID uuid.UUID, items []comingPost) ([]bool, error) {
	rules := map[uuid.UUID]scheduling.Rules{}
	out := make([]bool, len(items))
	for i, p := range items {
		r, ok := rules[p.SocialAccountID]
		if !ok {
			var err error
			if r, err = a.Engine.Rules(ctx, q, brandID, p.SocialAccountID); err != nil {
				return nil, err
			}
			rules[p.SocialAccountID] = r
		}
		out[i] = r.Closed(p.ScheduledAt)
	}
	return out, nil
}

// newlyCovered is what the periods now cover and did not before. A time of a series that was free for all of its
// accounts until now is marked to be spared the periods: the post for it is still made and goes out. One that a period
// already covered was never going to be made, and stays so.
func (a *API) newlyCovered(ctx context.Context, q *store.Queries, access *rbac.Access, b store.Brand, items []comingPost, before []bool) (*NewlyAffected, error) {
	after, err := a.closed(ctx, q, b.ID, items)
	if err != nil {
		return nil, err
	}
	covered := map[uuid.UUID]bool{}
	for i, p := range items {
		if before[i] && p.occurrence != uuid.Nil && !p.spared {
			covered[p.occurrence] = true
		}
	}
	var newly []AffectedPost
	var spare []uuid.UUID
	for i, p := range items {
		if before[i] || !after[i] || covered[p.occurrence] {
			continue
		}
		if p.occurrence != uuid.Nil {
			spare = append(spare, p.occurrence)
		}
		newly = append(newly, p.AffectedPost)
	}
	if len(spare) > 0 {
		if err := q.KeepThroughPeriods(ctx, store.KeepThroughPeriodsParams{WorkspaceID: b.WorkspaceID, Ids: spare}); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(newly, func(x, y AffectedPost) int {
		return cmp.Or(x.ScheduledAt.Compare(y.ScheduledAt), bytes.Compare(x.PostID[:], y.PostID[:]), bytes.Compare(x.SocialAccountID[:], y.SocialAccountID[:]))
	})
	out := &NewlyAffected{Affected: Affected{Count: len(newly), Posts: []AffectedPost{}}}
	listed := map[string]bool{}
	for _, p := range newly {
		k := counted(p)
		if _, seen := listed[k]; !seen {
			out.PostCount++
			listed[k] = out.PostCount <= maxAffected
		}
		if listed[k] && access.Has(rbac.PermPostsRead) {
			out.Posts = append(out.Posts, p)
		}
	}
	return out, nil
}

// counted names what PostCount counts once: a post on all its accounts, or one time of a repeating post.
func counted(p AffectedPost) string {
	if p.SeriesID != nil {
		return p.SeriesID.String() + p.ScheduledAt.UTC().Format(time.RFC3339Nano)
	}
	return p.PostID.String()
}
