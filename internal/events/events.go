// Package events tells outside systems what happened to posts: signed webhooks for published, failed, unknown,
// review requested and approval decided.
//
// A state change calls Emit in its own transaction. Emit only queues; the worker then writes one delivery per
// endpoint and sends it. A body holds identifiers, statuses and error codes, never post text, names or a platform's
// own words: the receiver reads what it needs with its API key.
package events

import (
	"context"
	"encoding/json"
	"log/slog"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Events. The names are a stored contract: add new ones, never rename or change their meaning.
const (
	PostPublished   = "post.published"
	PostFailed      = "post.failed" // also a partly published post: see status
	PostUnknown     = "post.unknown"
	ReviewRequested = "post.review_requested"
	ApprovalDecided = "approval.decided"
	// Ping is sent by the test button only.
	Ping = "ping"
	// Automation marks an endpoint that automation rules call; it is not an event of this list.
	Automation = "automation"
)

// Names are the events an endpoint can subscribe to.
var Names = []string{PostPublished, PostFailed, PostUnknown, ReviewRequested, ApprovalDecided}

// Outbox topics and the queue of deliveries, apart from everything that publishes.
const (
	TopicEvent   = "webhook.event"
	TopicDeliver = "webhook.deliver"
)

// Target is one destination of a post in an event body.
type Target struct {
	ID        uuid.UUID `json:"id"`
	Status    string    `json:"status"`
	ErrorCode string    `json:"error_code,omitempty"`
}

// Body is what a receiver gets.
type Body struct {
	ID          uuid.UUID  `json:"id"`
	Event       string     `json:"event"`
	Time        time.Time  `json:"time"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	BrandID     uuid.UUID  `json:"brand_id,omitzero"` // absent in the test of a workspace-wide endpoint
	PostID      *uuid.UUID `json:"post_id,omitempty"`
	Status      string     `json:"status,omitempty"`
	Decision    string     `json:"decision,omitempty"`
	Targets     []Target   `json:"targets,omitempty"`
}

var codeShape = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// Code keeps our own error codes; anything else (a platform may pass its own words through) becomes "other".
func Code(s string) string {
	if s == "" || codeShape.MatchString(s) {
		return s
	}
	return "other"
}

// Emit queues an event inside the transaction of q. It never fails the caller: the work is done in a savepoint and a
// failure is only logged, so that telling the outside world can never undo a publish.
func Emit(ctx context.Context, q *store.Queries, b Body) {
	if err := q.EventsSavepoint(ctx); err != nil {
		slog.WarnContext(ctx, "event not queued", "event", b.Event, "err", err)
		return
	}
	if err := emit(ctx, q, b); err != nil {
		slog.WarnContext(ctx, "event not queued", "event", b.Event, "err", err)
		if err := q.EventsRollback(ctx); err != nil {
			slog.WarnContext(ctx, "event savepoint not rolled back", "err", err)
		}
		return
	}
	if err := q.EventsRelease(ctx); err != nil {
		slog.WarnContext(ctx, "event savepoint not released", "err", err)
	}
}

func emit(ctx context.Context, q *store.Queries, b Body) error {
	subscribers, err := q.EventsSubscribers(ctx, store.EventsSubscribersParams{WorkspaceID: b.WorkspaceID, BrandID: &b.BrandID, Event: b.Event})
	if err != nil || len(subscribers) == 0 {
		return err
	}
	if b.ID == uuid.Nil {
		b.ID = uuid.Must(uuid.NewV7())
	}
	if b.Time.IsZero() {
		b.Time = time.Now().UTC()
	}
	_, err = outbox.Enqueue(ctx, q, &b.WorkspaceID, TopicEvent, b, time.Time{})
	return err
}

// Queue records one delivery to one endpoint and schedules it. key identifies the delivery to the receiver
// (X-DS-Delivery); queuing the same key again does nothing. An endpoint that is switched off gets a skipped record.
func Queue(ctx context.Context, q *store.Queries, hook store.Webhook, key, event string, body json.RawMessage) (uuid.UUID, error) {
	status := "pending"
	if !hook.Active {
		status = "ignored"
	}
	id, err := q.EventsInsertDelivery(ctx, store.EventsInsertDeliveryParams{WorkspaceID: hook.WorkspaceID, WebhookID: &hook.ID, Event: event,
		DedupeKey: key, PayloadHash: digest(body), Payload: body, Status: status})
	if isNoRows(err) {
		return uuid.Nil, nil
	}
	if err != nil || status != "pending" {
		return id, err
	}
	_, err = outbox.Enqueue(ctx, q, &hook.WorkspaceID, TopicDeliver, delivery{DeliveryID: id}, time.Time{})
	return id, err
}

type delivery struct {
	DeliveryID uuid.UUID `json:"delivery_id"`
}

// requeue schedules a delivery that already has its record.
func requeue(ctx context.Context, q *store.Queries, workspaceID, deliveryID uuid.UUID) error {
	_, err := outbox.Enqueue(ctx, q, &workspaceID, TopicDeliver, delivery{DeliveryID: deliveryID}, time.Time{})
	return err
}
