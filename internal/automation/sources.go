package automation

// Periodic event sources and pending schedules.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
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
	for _, trigger := range []string{TriggerScheduled, TriggerDeadline, TriggerTokenExpiring, TriggerPostPublished, TriggerPostFailed} {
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
	default:
		// Only what happened after the rule was created, so a new rule does not act on the backlog.
		since := now.Add(-eventWindow)
		if a.CreatedAt.After(since) {
			since = a.CreatedAt
		}
		list, err := q.AutoListTargetsSince(ctx, store.AutoListTargetsSinceParams{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID,
			Statuses: targetStatuses[a.TriggerType], Since: since})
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
		errs = append(errs, s.Fire(ctx, a, ev))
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
			if done, detail, err = s.trySchedule(ctx, q, *out.PostID); err != nil || !done {
				return err
			}
		}
		out.PendingSchedule = false
		out.Steps = append(out.Steps, Step{Type: ActionSchedulePost, Status: "done", Detail: detail})
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		return q.AutoFinishRun(ctx, store.AutoFinishRunParams{Status: run.Status, Output: raw, Error: run.Error, ID: run.ID})
	})
}
