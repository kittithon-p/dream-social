// Package series repeats a post: several dates at once (FR-CMP-034) or a daily, weekly or monthly rule with an end
// (FR-CMP-033). The times are written down when the series is made; shortly before each, a post of its own is created
// with the content of the source, asks for approval as the brand's policy says, and is scheduled when approved.
package series

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	// window is how far ahead posts are created, openLimit how many may wait to go out at once per series.
	window    = 28 * 24 * time.Hour
	openLimit = 10
)

// Occurrence states and reasons.
const (
	statePlanned   = "planned"
	stateWaiting   = "waiting"
	stateScheduled = "scheduled"
	stateSkipped   = "skipped"
	stateMissed    = "missed"
	stateCancelled = "cancelled"
)

// Service creates and runs series. Engine schedules the posts, Approval asks for review.
type Service struct {
	Pool     *pgxpool.Pool
	Approval *approval.Service
	Engine   posts.Engine
	Sched    *scheduling.Service
	Notifier *notify.Notifier
	Now      func() time.Time
}

// New returns a service with the default scheduling rules.
func New(pool *pgxpool.Pool, ap *approval.Service, engine posts.Engine, n *notify.Notifier) *Service {
	return &Service{Pool: pool, Approval: ap, Engine: engine, Sched: scheduling.NewService(), Notifier: n, Now: time.Now}
}

// Tick (scheduler job "post_series") creates the posts that are coming up, schedules those approved meanwhile and
// tells the managers about times that passed without approval.
func (s *Service) Tick(ctx context.Context) error {
	q := store.New(s.Pool)
	var errs []error
	waiting, err := q.WaitingOccurrences(ctx)
	if err != nil {
		return err
	}
	for _, w := range waiting {
		if err := s.settle(ctx, w); err != nil {
			errs = append(errs, err)
		}
	}
	ids, err := q.SeriesWithDueOccurrences(ctx, s.Now().Add(window))
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.materialize(ctx, id); err != nil {
			errs = append(errs, err) // one series that fails does not keep the others waiting
		}
	}
	if err := s.notifyMissed(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// materialize creates the posts of one series that fall into the window.
func (s *Service) materialize(ctx context.Context, seriesID uuid.UUID) error {
	q := store.New(s.Pool)
	for {
		open, err := q.CountOpenOccurrences(ctx, store.CountOpenOccurrencesParams{SeriesID: seriesID, AtTime: s.Now()})
		if err != nil || open >= openLimit {
			return err
		}
		planned, err := q.PlannedOccurrences(ctx, store.PlannedOccurrencesParams{SeriesID: seriesID, Until: s.Now().Add(window), RowLimit: 1})
		if err != nil || len(planned) == 0 {
			return err
		}
		stop := false
		err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			var err error
			stop, err = s.create(ctx, tx, seriesID, planned[0].ID)
			return err
		})
		if err != nil || stop {
			return err
		}
	}
}

// create turns one planned time into a post, in the transaction that records it, so that a restart never makes it
// twice. stop reports that the series is not to be continued now.
func (s *Service) create(ctx context.Context, tx pgx.Tx, seriesID, occurrenceID uuid.UUID) (stop bool, err error) {
	q := store.New(tx)
	ser, err := q.LockSeries(ctx, seriesID)
	if err != nil || ser.State != "active" {
		return true, ignoreNoRows(err)
	}
	all, err := q.ListOccurrences(ctx, ser.ID)
	if err != nil {
		return true, err
	}
	i := slices.IndexFunc(all, func(o store.PostOccurrence) bool { return o.ID == occurrenceID })
	if i < 0 || all[i].State != statePlanned {
		return false, nil
	}
	occ := all[i]
	set := func(state, reason string, postID *uuid.UUID) error {
		return q.SetOccurrence(ctx, store.SetOccurrenceParams{State: state, ReasonCode: reason, PostID: postID, ID: occ.ID})
	}
	// The person who set the series up must still be allowed to schedule for the brand.
	members, err := notify.Members(ctx, q, ser.WorkspaceID, ser.BrandID, rbac.PermPostsSchedule)
	if err != nil {
		return true, err
	}
	if !slices.Contains(members, ser.CreatedBy) {
		if err := q.SetSeriesState(ctx, store.SetSeriesStateParams{State: "paused", PauseReason: "creator_lost_access", ID: ser.ID}); err != nil {
			return true, err
		}
		return true, s.Notifier.SeriesPaused(ctx, q, ser.WorkspaceID, ser.BrandID)
	}
	if !occ.DueAt.After(s.Now()) {
		return false, set(stateMissed, "time_passed", nil)
	}
	// Nothing is created for an archived brand; its times wait until it is active again.
	brand, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: ser.WorkspaceID, ID: ser.BrandID})
	if db.IsNotFound(err) || (err == nil && brand.Status != "active") {
		return true, nil
	}
	if err != nil {
		return true, err
	}
	src, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: ser.WorkspaceID, ID: ser.SourcePostID})
	if db.IsNotFound(err) {
		if err := q.SetSeriesState(ctx, store.SetSeriesStateParams{State: "stopped", PauseReason: "source_removed", ID: ser.ID}); err != nil {
			return true, err
		}
		return true, s.Notifier.SeriesStopped(ctx, q, ser.WorkspaceID, ser.BrandID)
	}
	if err != nil {
		return true, err
	}
	if src.ExpiresAt != nil && src.ExpiresAt.Before(occ.DueAt) {
		return false, set(stateSkipped, "content_expired", nil)
	}
	version, err := q.GetPostVersion(ctx, ser.SourceVersionID)
	if err != nil {
		return true, err
	}

	// Asked of the source: a copy is written in the name of whoever set the series up.
	aiText, err := q.VersionWrittenByAI(ctx, version.ID)
	if err != nil {
		return true, err
	}

	direct := false
	if ser.SkipsApproval && !ser.MadeByAi {
		publishers, err := notify.Members(ctx, q, ser.WorkspaceID, ser.BrandID, rbac.PermPostsPublish)
		if err != nil {
			return true, err
		}
		direct = slices.Contains(publishers, ser.CreatedBy)
	}

	// A savepoint: a time that breaks a rule leaves no post behind.
	state, reason := "", ""
	var postID uuid.UUID
	err = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
		q := store.New(sp)
		post, v, content, asSeen, err := posts.CopyForOccurrence(ctx, q, src, version, ser.CreatedBy)
		if err != nil {
			return err
		}
		postID = post.ID
		// Linked first: the duplicate-content rule lets the posts of one series repeat.
		if err := q.SetOccurrence(ctx, store.SetOccurrenceParams{State: statePlanned, PostID: &post.ID, ID: occ.ID}); err != nil {
			return err
		}
		if _, issues := compose.Check(content, v.CampaignUtm, true); compose.HasErrors(issues) {
			return refusal("content_invalid")
		}
		for _, t := range content.Targets {
			vs, err := s.Sched.Validate(ctx, q, scheduling.Target{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, AccountID: t.SocialAccountID, PostID: post.ID,
				Format: t.Format, ContentKind: post.ContentKind, ContentHash: v.ContentHash, ExpiresAt: post.ExpiresAt, StrictExpiry: post.StrictExpiry}, occ.DueAt)
			if err != nil {
				return err
			}
			// A paused account or queue may be resumed by then.
			vs = slices.DeleteFunc(vs, func(v scheduling.Violation) bool {
				return v.Code == scheduling.CodeAccountPaused || v.Code == scheduling.CodeQueuePaused || v.Code == scheduling.CodeEmergencyStop
			})
			if occ.IgnorePeriods {
				vs = scheduling.SparePeriods(vs)
			}
			if len(vs) > 0 {
				return refusal(vs[0].Code)
			}
		}
		locked, err := q.GetPostByIDForUpdate(ctx, post.ID)
		if err != nil {
			return err
		}
		creator := ser.CreatedBy
		actor := approval.Actor{Type: "user", UserID: &creator, Person: &creator, Via: "automation", IsAI: ser.MadeByAi || aiText}
		var opts []approval.SubmitOption
		// A series an API key set up or changed does what the brand says for such a key at this moment (ADR-023).
		held := false
		if ser.ByApiKey {
			if held, err = approval.KeysWaitForAPerson(ctx, q, ser.WorkspaceID, ser.BrandID); err != nil {
				return err
			}
			// AI text of such a series is like a person's where the brand does not wait; what an AI set up stays its work.
			actor.IsAI = ser.MadeByAi
			if held {
				opts = append(opts, approval.ForceReview())
			}
		}
		// Whoever set the series up and may still publish needs no approval for its posts, as for a single one. A
		// campaign or expiry that was changed since is not what they saw, so such a copy asks like any other.
		if direct && asSeen && !held {
			if err := s.Approval.Release(ctx, q, locked, v, content, actor); err != nil {
				return err
			}
			state = stateScheduled
			return s.scheduleAt(ctx, q, ser, occ, post.ID, v.ID, true)
		}
		if actor.IsAI || aiText {
			actor.Type = "automation" // kept with the request: an ordinary API key does not release what an AI set up
		}
		res, err := s.Approval.SubmitVersion(ctx, q, locked, v, content, actor, "", opts...)
		if err != nil {
			return err
		}
		if !res.AutoApproved {
			state = stateWaiting
			return nil
		}
		state = stateScheduled
		return s.scheduleAt(ctx, q, ser, occ, post.ID, v.ID, false)
	})
	var no refusal
	switch {
	case errors.As(err, &no):
		return false, set(stateSkipped, string(no), nil)
	case refusedBy(err) != "":
		return false, set(stateSkipped, refusedBy(err), nil)
	case err != nil:
		return true, err
	}
	return false, set(state, reason, &postID)
}

// refusal ends the savepoint of an occurrence that must not be created.
type refusal string

func (r refusal) Error() string { return string(r) }

// refusedBy is the code of an answer that says this time cannot be used (rules, plan limits, unusable content).
func refusedBy(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) && e.Status < 500 {
		return e.Code
	}
	return ""
}

// scheduleAt schedules the copy of a time in the name of whoever set the series up; released says that nobody
// approved it.
func (s *Service) scheduleAt(ctx context.Context, q *store.Queries, ser store.PostSeries, occ store.PostOccurrence, postID, versionID uuid.UUID, released bool) error {
	post, err := q.GetPostByIDForUpdate(ctx, postID)
	if err != nil {
		return err
	}
	targets, err := s.Engine.Schedule(ctx, q, posts.ScheduleInput{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, VersionID: versionID,
		Mode: "at", At: &occ.DueAt, ActorType: "user", ActorUserID: &ser.CreatedBy, IgnorePeriods: occ.IgnorePeriods})
	if err != nil {
		return err
	}
	meta := map[string]any{"version_id": versionID.String(), "targets": len(targets), "mode": "at", "series_id": ser.ID.String()}
	if released {
		meta["without_approval"] = true
	}
	return audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &post.WorkspaceID, BrandID: &post.BrandID, Action: "post.schedule", TargetType: "post",
		TargetID: post.ID.String(), Metadata: meta, ActorUserID: &ser.CreatedBy})
}

// settle looks after an occurrence that waited for approval. Everything is read again under the series lock, so
// that a stop or a person's own new time at the same moment is not overwritten.
func (s *Service) settle(ctx context.Context, w store.WaitingOccurrencesRow) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		ser, err := q.LockSeries(ctx, w.SeriesID)
		if err != nil {
			return ignoreNoRows(err)
		}
		occ, err := q.LockOccurrence(ctx, w.ID)
		if err != nil || occ.State != stateWaiting {
			return ignoreNoRows(err)
		}
		set := func(state, reason string) error {
			return q.SetOccurrence(ctx, store.SetOccurrenceParams{State: state, ReasonCode: reason, ID: occ.ID})
		}
		if occ.PostID == nil {
			return set(stateCancelled, "post_removed")
		}
		post, err := q.GetPostByIDForUpdate(ctx, *occ.PostID)
		if errors.Is(err, pgx.ErrNoRows) {
			return set(stateCancelled, "post_removed")
		}
		if err != nil {
			return err
		}
		switch {
		case post.DeletedAt != nil:
			return set(stateCancelled, "post_removed")
		case post.Status == "SCHEDULED" || post.Status == "QUEUED" || post.Status == "PUBLISHED":
			return set(stateScheduled, "")
		case post.Status == "REJECTED":
			return set(stateSkipped, "rejected")
		case post.Status == "CANCELLED":
			return set(stateCancelled, "")
		case post.Status == "PROCESSING" || post.Status == "PARTIALLY_PUBLISHED" || post.Status == "FAILED" || post.Status == "PAUSED":
			// A person sent or scheduled it: what became of it shows on the post, it was not missed for want of approval.
			return set(stateScheduled, "")
		case !occ.DueAt.After(s.Now()):
			// Never published late: a person decides what happens with the approved or unapproved post.
			return set(stateMissed, "not_approved_in_time")
		case post.Status != "APPROVED" || post.ApprovedVersionID == nil:
			return nil
		}
		err = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			return s.scheduleAt(ctx, store.New(sp), ser, occ, post.ID, *post.ApprovedVersionID, false)
		})
		if refused := refusedBy(err); refused == "brand_inactive" {
			return nil // waits for the brand; missed if its time passes first
		} else if refused != "" {
			return set(stateSkipped, refused)
		}
		if err != nil {
			return err
		}
		return set(stateScheduled, "")
	})
}

func (s *Service) notifyMissed(ctx context.Context) error {
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		rows, err := q.ClaimMissedOccurrences(ctx)
		if err != nil {
			return err
		}
		counts := map[store.ClaimMissedOccurrencesRow]int{}
		for _, r := range rows {
			counts[r]++
		}
		for b, n := range counts {
			if err := s.Notifier.SeriesMissed(ctx, q, b.WorkspaceID, b.BrandID, n); err != nil {
				return err
			}
		}
		return nil
	})
}

func ignoreNoRows(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

func marshalRule(r Rule) []byte {
	b, _ := json.Marshal(r)
	return b
}
