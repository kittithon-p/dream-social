package automation

// Outgoing webhooks: HTTPS only, signed like the inbound generic format, sent from the outbox.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/events"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/ratelimit"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicWebhook delivers one outgoing webhook call.
const TopicWebhook = "automation.webhook"

type webhookCall struct {
	WorkspaceID uuid.UUID       `json:"workspace_id"`
	WebhookID   uuid.UUID       `json:"webhook_id"`
	Key         string          `json:"key"` // run id and step: the receiver's idempotency key
	Body        json.RawMessage `json:"body"`
}

func webhookAAD(id uuid.UUID) string { return "webhook:" + id.String() + ":secret" }

// RegisterHandlers adds the outbox handlers of this module.
func (s *Service) RegisterHandlers(m map[string]outbox.Handler) {
	m[TopicWebhook] = s.deliver
	m[TopicRun] = s.handleRun
	m[TopicCancel] = s.handleCancel
	m[TopicFire] = s.handleFire
	m[TopicUpdate] = s.handleUpdatePost
	s.sender().RegisterHandlers(m) // event webhooks
}

func (s *Service) queueWebhook(ctx context.Context, q *store.Queries, a store.Automation, runID uuid.UUID, step int, webhookID uuid.UUID, ev Event, postID *uuid.UUID) error {
	hook, err := q.IntgGetWebhook(ctx, store.IntgGetWebhookParams{WorkspaceID: a.WorkspaceID, ID: webhookID})
	if db.IsNotFound(err) || (err == nil && (!hook.Active || (hook.BrandID != nil && *hook.BrandID != a.BrandID))) {
		return fmt.Errorf("the webhook of this action is not available")
	}
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"event": "automation." + ev.Trigger, "automation_id": a.ID, "run_id": runID, "brand_id": a.BrandID,
		"article_id": ev.ArticleID, "post_id": postID})
	if err != nil {
		return err
	}
	_, err = outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicWebhook, webhookCall{WorkspaceID: a.WorkspaceID, WebhookID: hook.ID,
		Key: runID.String() + ":" + strconv.Itoa(step), Body: body}, time.Time{})
	return err
}

func (s *Service) deliver(ctx context.Context, ev store.OutboxEvent) error {
	var call webhookCall
	if err := json.Unmarshal(ev.Payload, &call); err != nil {
		return err
	}
	q := s.q()
	hook, err := q.IntgGetWebhook(ctx, store.IntgGetWebhookParams{WorkspaceID: call.WorkspaceID, ID: call.WebhookID})
	if db.IsNotFound(err) || (err == nil && !hook.Active) {
		return nil
	}
	if err != nil {
		return err
	}
	// Signing, the record of attempts and switching off a dead endpoint are the same as for event webhooks.
	busy, err := s.sender().DeliverNow(ctx, hook, call.Key, events.Automation, call.Body)
	if busy {
		_, err = outbox.Enqueue(ctx, q, &call.WorkspaceID, TopicWebhook, call, s.Now().Add(10*time.Second))
	}
	return err
}

// sender is created once, so that its limit on running deliveries holds across calls.
func (s *Service) sender() *events.Service {
	s.senderOnce.Do(func() {
		s.events = events.New(s.Pool, s.Keys, s.Notifier, ratelimit.NewMemory(), slog.Default())
		s.events.Client = doer(func(r *http.Request) (*http.Response, error) { return s.Webhooks.Do(r) })
		s.events.Now = func() time.Time { return s.Now() }
	})
	return s.events
}

type doer func(*http.Request) (*http.Response, error)

func (d doer) Do(r *http.Request) (*http.Response, error) { return d(r) }
