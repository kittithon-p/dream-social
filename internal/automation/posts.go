package automation

// Actions on posts: reminders before a deadline and rewriting unpublished posts.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicUpdate rewrites one post.
const TopicUpdate = "automation.update_post"

const reminderHour = 9

// thresholdEvents lists the published posts whose newest real numbers reach the threshold. A metric the platform did
// not report never does. Each target fires once per threshold.
func (s *Service) thresholdEvents(ctx context.Context, q *store.Queries, a store.Automation, cfg TriggerConfig, base Event) ([]Event, error) {
	days := cfg.WindowDays
	if days == 0 {
		days = 7
	}
	since := s.Now().AddDate(0, 0, -days)
	rows, err := q.AutoListLatestMetrics(ctx, store.AutoListLatestMetricsParams{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, FetchedAfter: a.CreatedAt,
		PublishedAfter: &since})
	if err != nil {
		return nil, err
	}
	var out []Event
	for _, m := range rows {
		v, ok := metricValue(cfg.Metric, map[string]*int64{"impressions": m.Impressions, "reach": m.Reach, "views": m.Views, "likes": m.Likes,
			"comments": m.Comments, "shares": m.Shares, "engagements": m.Engagements})
		if !ok || v < cfg.AtLeast {
			continue
		}
		ev := base
		id := m.PostID
		ev.PostID, ev.Key = &id, fmt.Sprintf("engagement:%s:%s:%g", m.PostTargetID, cfg.Metric, cfg.AtLeast)
		ev.Note = fmt.Sprintf("%s = %.2f", cfg.Metric, v)
		run, err := q.AutoRunByPost(ctx, store.AutoRunByPostParams{WorkspaceID: a.WorkspaceID, PostID: id.String()})
		if err == nil {
			ev.Chain = append(run.Chain, run.AutomationID)
		} else if !db.IsNotFound(err) {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, nil
}

// createReminder drafts a post a number of days before the deadline of the event's article, submits it under the brand
// policy and leaves it to be scheduled at that time once approved.
func (s *Service) createReminder(ctx context.Context, q *store.Queries, a store.Automation, act Action, sit situation, ev Event, w *written, out *Output) (Step, error) {
	step := Step{Type: act.Type, Status: "skipped"}
	if sit.article == nil || sit.article.ExpiresAt == nil {
		step.Detail = "the article has no deadline"
		return step, nil
	}
	deadline := *sit.article.ExpiresAt
	loc := sit.facts.Now.Location()
	d := deadline.In(loc).AddDate(0, 0, -act.DaysBefore)
	at := time.Date(d.Year(), d.Month(), d.Day(), reminderHour, 0, 0, 0, loc)
	if !at.After(s.Now()) || !at.Before(deadline) {
		step.Detail = "the reminder time has passed or is not before the deadline"
		return step, nil
	}
	// The same reminder for the same accounts is made once, whichever rule asks. The article is locked by this
	// transaction, so two runs cannot both pass.
	accounts := make([]string, 0, len(act.AccountIDs))
	for _, id := range act.AccountIDs {
		accounts = append(accounts, id.String())
	}
	slices.Sort(accounts)
	key := fmt.Sprintf("%s:%d:%d:%s", sit.article.ID, act.DaysBefore, deadline.Unix(), strings.Join(accounts, ","))
	exists, err := q.AutoReminderExists(ctx, store.AutoReminderExistsParams{WorkspaceID: a.WorkspaceID, ReminderKey: key})
	if err != nil || exists {
		step.Detail = "this reminder already exists"
		return step, err
	}
	// Words like "3 days left" are only true on their own day: the post expires with it.
	expires := deadline
	if end := time.Date(at.Year(), at.Month(), at.Day()+1, 0, 0, 0, 0, loc); end.Before(expires) {
		expires = end
	}
	art := *sit.article
	art.ExpiresAt = &expires
	own := sit
	own.article = &art
	own.reminder = true
	post, st, err := s.createDraft(ctx, q, a, act, own, nil, picture{})
	if err != nil || st.Status != "done" {
		return st, err
	}
	detail, err := s.submit(ctx, q, a, post.ID, false, false)
	if err != nil {
		return st, err
	}
	out.PostID, out.ScheduleAt, out.Deadline, out.ReminderKey, out.PendingSchedule = &post.ID, &at, &deadline, key, true
	st.Detail = "reminder for " + at.Format(time.RFC3339) + ": " + detail
	return st, nil
}

// deadlineMoved reports that the article a reminder was planned from no longer has that deadline.
func (s *Service) deadlineMoved(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, out Output) (bool, error) {
	post, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: workspaceID, ID: *out.PostID})
	if db.IsNotFound(err) || (err == nil && post.ArticleID == nil) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	art, err := q.IntgGetArticle(ctx, store.IntgGetArticleParams{WorkspaceID: workspaceID, ID: *post.ArticleID})
	if err != nil {
		return false, err
	}
	return art.Status != "published" || art.ExpiresAt == nil || !art.ExpiresAt.Equal(*out.Deadline), nil
}

type updateTask struct {
	WorkspaceID  uuid.UUID `json:"workspace_id"`
	AutomationID uuid.UUID `json:"automation_id"`
	PostID       uuid.UUID `json:"post_id"`
	Caption      string    `json:"caption"`
	// The state the caption was written for: a newer article revision or a later edit by a person wins.
	ArticleID       *uuid.UUID `json:"article_id,omitempty"`
	ArticleRevision int32      `json:"article_revision,omitempty"`
	VersionID       uuid.UUID  `json:"version_id"`
}

// queueUpdate queues one rewrite per post of the event's article (or the event's post).
func (s *Service) queueUpdate(ctx context.Context, q *store.Queries, a store.Automation, act Action, sit situation) (string, error) {
	var ids []uuid.UUID
	switch {
	case sit.article != nil:
		list, err := q.IntgListArticlePosts(ctx, store.IntgListArticlePostsParams{WorkspaceID: a.WorkspaceID, ArticleID: &sit.article.ID})
		if err != nil {
			return "", err
		}
		ids = list
	case sit.post != nil:
		ids = []uuid.UUID{sit.post.ID}
	}
	for _, id := range ids {
		post, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: id})
		if err != nil {
			return "", err
		}
		if post.CurrentVersionID == nil {
			continue
		}
		task := updateTask{WorkspaceID: a.WorkspaceID, AutomationID: a.ID, PostID: id, Caption: expand(act.Template, sit), VersionID: *post.CurrentVersionID}
		if sit.article != nil {
			task.ArticleID, task.ArticleRevision = &sit.article.ID, sit.article.Revision
		}
		if _, err := outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicUpdate, task, time.Time{}); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%d post(s) queued for update", len(ids)), nil
}

// handleUpdatePost writes a new version of an unpublished post. The old approval ends with the old text: the post is
// taken off the schedule and, unless it was a draft, submitted again under the brand policy.
func (s *Service) handleUpdatePost(ctx context.Context, ev store.OutboxEvent) error {
	var t updateTask
	if err := json.Unmarshal(ev.Payload, &t); err != nil {
		return err
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		a, err := q.AutoGet(ctx, store.AutoGetParams{WorkspaceID: t.WorkspaceID, ID: t.AutomationID})
		if db.IsNotFound(err) || (err == nil && a.Status != "active") {
			return nil
		}
		if err != nil {
			return err
		}
		post, err := q.GetPostByIDForUpdate(ctx, t.PostID)
		if db.IsNotFound(err) || (err == nil && (post.BrandID != a.BrandID || post.WorkspaceID != a.WorkspaceID || post.DeletedAt != nil || post.CurrentVersionID == nil)) {
			return nil
		}
		if err != nil {
			return err
		}
		states, err := q.IntgListPostTargetStates(ctx, post.ID)
		if err != nil {
			return err
		}
		var stop []uuid.UUID
		for _, x := range states {
			switch x.Status {
			case "PUBLISHED", "UNKNOWN":
				return nil // part of it is out: a person decides what to change
			case "PROCESSING":
				return errStillPublishing
			case "SCHEDULED", "QUEUED", "PAUSED", "FAILED", "APPROVED", "PENDING_REVIEW":
				stop = append(stop, x.ID)
			}
		}
		if post.Status == "CANCELLED" || post.Status == "EXPIRED" {
			return nil
		}
		v, err := q.GetPostVersion(ctx, *post.CurrentVersionID)
		if err != nil {
			return err
		}
		if v.ID != t.VersionID && v.CreatedByType != posts.AuthorSystem && v.CreatedByType != posts.AuthorAutomation {
			return nil // somebody edited the post meanwhile
		}
		if t.ArticleID != nil {
			art, err := q.IntgGetArticle(ctx, store.IntgGetArticleParams{WorkspaceID: t.WorkspaceID, ID: *t.ArticleID})
			if err != nil {
				return err
			}
			if art.Revision != t.ArticleRevision || art.Status != "published" {
				return nil // a newer change of the article has its own run
			}
		}
		content, err := compose.LoadVersion(ctx, q, post, v)
		if err != nil {
			return err
		}
		if content.Caption == t.Caption {
			return nil // already says this
		}
		wasDraft := post.Status == "DRAFT"
		if len(stop) > 0 {
			if err := s.Engine.CancelTargets(ctx, q, a.WorkspaceID, stop, "automation: "+a.Name); err != nil {
				return err
			}
		}
		if post, err = q.GetPostByIDForUpdate(ctx, post.ID); err != nil {
			return err
		}
		if err := s.Approval.WithdrawApproval(ctx, q, post, "updated_by_automation"); err != nil {
			return err
		}
		if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: "DRAFT", ClearApproval: true, ID: post.ID}); err != nil {
			return err
		}
		post.ApprovedVersionID, post.Status = nil, "DRAFT"
		content.Caption = t.Caption
		for i := range content.Targets {
			content.Targets[i].Caption = nil
		}
		content.Overrides = nil
		author := posts.AuthorSystem
		if a.AiAuthored {
			author = posts.AuthorAutomation
		}
		post, nv, err := posts.ReviseDraft(ctx, q, post, posts.Draft{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID, Title: post.Title, Author: author,
			Content: content, Note: "automation " + a.Name, ExpiresAt: post.ExpiresAt})
		if err != nil {
			return err
		}
		if a.ByApiKey {
			if err := q.MarkPostByKeyRule(ctx, store.MarkPostByKeyRuleParams{WorkspaceID: a.WorkspaceID, ID: post.ID}); err != nil {
				return err
			}
		}
		if !wasDraft {
			editor := a.UpdatedByUserID
			if editor == nil {
				editor = a.CreatedByUserID
			}
			actor := approval.Actor{Type: "system", IsAI: a.AiAuthored, Via: "automation", Person: editor}
			if a.AiAuthored {
				actor.Type = "automation"
			}
			c, err := compose.LoadVersion(ctx, q, post, nv)
			if err != nil {
				return err
			}
			// A person looks at rewritten text whatever the brand policy says: the article-change sync asks the same, and
			// the outcome must not depend on which of the two runs first.
			if _, err := s.Approval.SubmitVersion(ctx, q, post, nv, c, actor, "automation: "+a.Name, approval.ForceReview()); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &a.BrandID, Action: "automation.update_post", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"automation_id": a.ID.String(), "stopped_targets": len(stop)}})
	})
}
