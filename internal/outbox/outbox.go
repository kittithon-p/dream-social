// Package outbox implements the transactional outbox: business code inserts an event in its own transaction, the
// scheduler relays due events to Asynq, and the worker processes them idempotently (PostgreSQL stays the source of
// truth, so a lost Redis is recovered by re-relaying events that were never marked processed).
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Topics.
const (
	TopicEmailSend = "email.send"
	// TopicMediaTranscode converts one video (internal/media).
	TopicMediaTranscode = "media.transcode"
)

// QueueMedia is the Asynq queue of video conversions, apart from everything that sends posts.
const (
	QueueMedia = "media"
	// QueueWebhooks holds deliveries to outside endpoints, so that a slow receiver never delays publishing.
	QueueWebhooks = "webhooks"
)

// TaskType is the single Asynq task type that carries outbox event ids.
const TaskType = "outbox:event"

// TaskPayload is the Asynq payload: only the id, the event body stays in PostgreSQL.
type TaskPayload struct {
	EventID uuid.UUID `json:"event_id"`
}

// Enqueue inserts an event; call it with the Queries of the business transaction. A zero at means "immediately"
// (evaluated by the database clock).
func Enqueue(ctx context.Context, q *store.Queries, workspaceID *uuid.UUID, topic string, payload any, at time.Time) (uuid.UUID, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return uuid.Nil, err
	}
	var avail *time.Time
	if !at.IsZero() {
		avail = &at
	}
	ev, err := q.InsertOutboxEvent(ctx, store.InsertOutboxEventParams{TraceParent: tracing.Traceparent(ctx), WorkspaceID: workspaceID, Topic: topic, Payload: raw, AvailableAt: avail})
	return ev.ID, err
}

// emailPayload stores the message encrypted: e-mails carry one-time links (reset, invitation) that must not sit in the
// database in clear text.
type emailPayload struct {
	Ciphertext string `json:"ciphertext"`
}

const emailAAD = "outbox:" + TopicEmailSend

// EnqueueEmail encrypts m and inserts an email.send event.
func EnqueueEmail(ctx context.Context, q *store.Queries, kr *security.Keyring, workspaceID *uuid.UUID, m mail.Message) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	ct, err := kr.Encrypt(raw, emailAAD)
	if err != nil {
		return err
	}
	_, err = Enqueue(ctx, q, workspaceID, TopicEmailSend, emailPayload{Ciphertext: ct}, time.Time{})
	return err
}

// DecodeEmail reverses EnqueueEmail.
func DecodeEmail(kr *security.Keyring, payload json.RawMessage) (mail.Message, error) {
	var p emailPayload
	var m mail.Message
	if err := json.Unmarshal(payload, &p); err != nil {
		return m, fmt.Errorf("outbox: bad email payload: %w", err)
	}
	pt, err := kr.Decrypt(p.Ciphertext, emailAAD)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(pt, &m)
	return m, err
}
