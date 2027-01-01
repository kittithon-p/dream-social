package automation

// Periodic event sources and pending schedules.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	eventWindow    = 24 * time.Hour
	pendingWindow  = 14 * 24 * time.Hour
	defaultDaysDue = 3
)

var targetStatuses = map[string][]string{TriggerPostPublished: {"PUBLISHED"}, TriggerPostFailed: {"FAILED", "UNKNOWN"}}

// Tick fires time and state based triggers and schedules posts that were approved since their run. Run it every
// minute as a scheduler job. Every event has a stable key, so running it again does nothing.
func (s *Service) Tick(ctx context.Context) error {
	var errs []error
	for _, trigger := range []string{TriggerScheduled, TriggerDeadline, TriggerTokenExpiring, TriggerPostPublished, TriggerPostFailed,
		TriggerEngagement} {
		list, err := s.q().AutoListByTrigger(ctx, trigger)
		if err != nil {
			return err
		}
		for _, a := range list {
			if err := s.tickOne(ctx, a); err != nil {
				errs = append(errs, fmt.Errorf("automation %s: %w", a.ID, err))
			}
		}
	}
	return errors.Join(append(errs, s.schedulePending(ctx))...)
}

func (s *Service) tickOne(ctx context.Context, a store.Automation) error {
	q := s.q()
	var cfg TriggerConfig
	if err := json.Unmarshal(a.TriggerConfig, &cfg); err != nil {
		return err
	}
	days := cfg.DaysBefore
	if days == 0 {
		days = defaultDaysDue
	}
	now := s.Now()
	base := Event{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, Trigger: a.TriggerType}
	var events []Event
	switch a.TriggerType {
	case TriggerScheduled:
		brand, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: a.BrandID})
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(brand.Timezone)
		if err != nil {
			return err
		}
		if key, ok := due(cfg, now.In(loc)); ok {
			ev := base
			ev.Key = key
			events = append(events, ev)
		}
	case TriggerDeadline:
		list, err := q.AutoListExpiringArticles(ctx, store.AutoListExpiringArticlesParams{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, Now: now,
			Before: now.AddDate(0, 0, days)})
		if err != nil {
			return err
		}
		for _, art := range list {
			ev := base
			id := art.ID
			ev.ArticleID, ev.Key = &id, fmt.Sprintf("deadline:%s:%d", id, art.ExpiresAt.Unix())
			events = append(events, ev)
		}
	case TriggerTokenExpiring:
		list, err := q.AutoListExpiringTokens(ctx, store.AutoListExpiringTokensParams{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, Before: now.AddDate(0, 0, days)})
		if err != nil {
			return err
		}
		for _, t := range list {
			ev := base
			ev.Key, ev.Note = fmt.Sprintf("token:%s:%d", t.ID, t.ExpiresAt.Unix()), t.DisplayName
			events = append(events, ev)
		}
	case TriggerEngagement:
		list, err := s.thresholdEvents(ctx, q, a, cfg, base)
		if err != nil {
			return err
		}
		events = list
	default:
		// Only what happened after the rule was created, so a new rule does not act on the backlog.
		since := now.Add(-eventWindow)
		if a.CreatedAt.After(since) {
			since = a.CreatedAt
		}
		list, err := q.AutoListTargetsSince(ctx, store.AutoListTargetsSinceParams{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID,
			Statuses: targetStatuses[a.TriggerType], Since: since,
			AutomationID: a.ID})
		if err != nil {
			return err
		}
		for _, t := range list {
			ev := base
			id := t.PostID
			ev.PostID, ev.Key = &id, fmt.Sprintf("target:%s:%s", t.ID, t.Status)
			// A post made by an automation carries that chain: rules cannot feed themselves for ever.
			run, err := q.AutoRunByPost(ctx, store.AutoRunByPostParams{WorkspaceID: a.WorkspaceID, PostID: id.String()})
			if err == nil {
				ev.Chain = append(run.Chain, run.AutomationID)
			} else if !db.IsNotFound(err) {
				return err
			}
			events = append(events, ev)
		}
	}
	var errs []error
	for _, ev := range events {
		errs = append(errs, s.dispatch(ctx, a, ev))
	}
	return errors.Join(errs...)
}

// schedulePending schedules the posts of runs that were waiting for approval.
func (s *Service) schedulePending(ctx context.Context) error {
	runs, err := s.q().AutoListPendingSchedules(ctx, s.Now().Add(-pendingWindow))
	if err != nil {
		return err
	}
	var errs []error
	for _, run := range runs {
		var out Output
		if err := json.Unmarshal(run.Output, &out); err != nil || out.PostID == nil {
			continue
		}
		errs = append(errs, s.schedulePost(ctx, run)) // failures are tried again next time
	}
	return errors.Join(errs...)
}

// schedulePost schedules the post of one waiting run. A rule violation or a full calendar is final: the attempt is
// rolled back and the reason recorded.
func (s *Service) schedulePost(ctx context.Context, run store.AutomationRun) error {
	err := s.settle(ctx, run, "")
	var final *httpx.Error
	if errors.As(err, &final) && final.Status != http.StatusConflict {
		err = s.settle(ctx, run, "not scheduled: "+clip(final.Message, 300))
	}
	return err
}

// settle schedules the post of one waiting run, or records giveUp, in one transaction.
func (s *Service) settle(ctx context.Context, run store.AutomationRun, giveUp string) error {
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// Locked and read again: the worker and the periodic job may both arrive here.
		run, err := q.AutoLockRun(ctx, run.ID)
		if err != nil {
			return err
		}
		var out Output
		if err := json.Unmarshal(run.Output, &out); err != nil {
			return err
		}
		if !out.PendingSchedule || out.PostID == nil {
			return nil
		}
		detail := giveUp
		if giveUp == "" {
			var done bool
			var err error
			if out.Deadline != nil {
				moved, err := s.deadlineMoved(ctx, q, run.WorkspaceID, out)
				if err != nil {
					return err
				}
				if moved {
					out.PendingSchedule = false
					out.Steps = append(out.Steps, Step{Type: ActionReminder, Status: "skipped", Detail: "the deadline changed; not scheduled"})
					if err := s.tellNotScheduled(ctx, q, run, *out.PostID, "deadline_changed"); err != nil {
						return err
					}
					return s.saveOutput(ctx, q, run, out)
				}
			}
			if done, detail, err = s.trySchedule(ctx, q, *out.PostID, out.ScheduleAt); err != nil || !done {
				return err
			}
		}
		out.PendingSchedule = false
		out.Steps = append(out.Steps, Step{Type: ActionSchedulePost, Status: "done", Detail: detail})
		if giveUp != "" || strings.HasPrefix(detail, "missed") {
			if err := s.tellNotScheduled(ctx, q, run, *out.PostID, detail); err != nil {
				return err
			}
		}
		return s.saveOutput(ctx, q, run, out)
	})
}

func (s *Service) saveOutput(ctx context.Context, q *store.Queries, run store.AutomationRun, out Output) error {
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return q.AutoFinishRun(ctx, store.AutoFinishRunParams{Status: run.Status, Output: raw, Error: run.Error, ID: run.ID})
}

// tellNotScheduled tells the people who can schedule that a post of a rule will not go out by itself.
func (s *Service) tellNotScheduled(ctx context.Context, q *store.Queries, run store.AutomationRun, postID uuid.UUID, detail string) error {
	a, err := q.AutoGet(ctx, store.AutoGetParams{WorkspaceID: run.WorkspaceID, ID: run.AutomationID})
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	params := map[string]any{"name": a.Name, "detail": locales.ReasonText(detail)}
	if locales.Has("statusReasons", detail) {
		params["detail_code"] = detail
	}
	return s.send(ctx, q, a, "automation_failed", "automation_not_scheduled", params, "/posts/"+postID.String(), rbac.PermPostsSchedule)
}

// dispatch runs a rule that time or a state set off. In the scheduler it only queues the run: a run may download and
// decode pictures and call AI, which belongs in the worker, not next to what sends due posts.
func (s *Service) dispatch(ctx context.Context, a store.Automation, ev Event) error {
	if !s.Deferred {
		return s.Fire(ctx, a, ev)
	}
	if on, err := s.Plans.Allowed(ctx, s.q(), a.WorkspaceID, plans.FeatureAutomation); err != nil || !on {
		return err
	}
	// The worker may be behind: what already waits is not queued again every minute.
	if waiting, err := s.q().AutoFireWaiting(ctx, store.AutoFireWaitingParams{AutomationID: a.ID.String(), DedupeKey: ev.Key}); err != nil || waiting {
		return err
	}
	if _, err := s.q().AutoGetRunByKey(ctx, store.AutoGetRunByKeyParams{AutomationID: a.ID, DedupeKey: ev.Key}); !db.IsNotFound(err) {
		return err // already run, or the lookup failed
	}
	_, err := outbox.Enqueue(ctx, s.q(), &a.WorkspaceID, TopicFire, fireTask{AutomationID: a.ID, Event: ev}, time.Time{})
	return err
}
