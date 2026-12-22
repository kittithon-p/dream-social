package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Handler processes one event payload. It must be idempotent: delivery is at-least-once.
type Handler func(ctx context.Context, ev store.OutboxEvent) error

// Processor is the Asynq handler for TaskType.
type Processor struct {
	Pool     *pgxpool.Pool
	Log      *slog.Logger
	Handlers map[string]Handler
}

// ProcessTask loads the event from PostgreSQL, skips already processed ones, runs the topic handler and records the
// outcome. On the final failed attempt the event is marked dead (visible in the dead-letter view).
func (p *Processor) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var payload TaskPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("outbox: bad task payload: %w: %w", err, asynq.SkipRetry)
	}
	q := store.New(p.Pool)
	ev, err := q.GetOutboxEvent(ctx, payload.EventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // purged by retention
	}
	if err != nil {
		return err
	}
	if ev.Status == "processed" || ev.Status == "dead" {
		return nil
	}
	h, ok := p.Handlers[ev.Topic]
	if !ok {
		_ = q.MarkOutboxDead(ctx, store.MarkOutboxDeadParams{ID: ev.ID, LastError: ptr("no handler for topic " + ev.Topic)})
		return fmt.Errorf("outbox: no handler for %s: %w", ev.Topic, asynq.SkipRetry)
	}
	ctx, span := tracing.Resume(ctx, ev.TraceParent, ev.CreatedAt, "outbox.event", tracing.EventID(ev.ID), tracing.Topic(ev.Topic))
	defer span.End()
	if err := h(ctx, ev); err != nil {
		span.Fail(err)
		retried, ok1 := asynq.GetRetryCount(ctx)
		maxRetry, ok2 := asynq.GetMaxRetry(ctx)
		if ok1 && ok2 && retried >= maxRetry {
			_ = q.MarkOutboxDead(ctx, store.MarkOutboxDeadParams{ID: ev.ID, LastError: ptr(err.Error())})
		} else {
			_ = q.RecordOutboxError(ctx, store.RecordOutboxErrorParams{ID: ev.ID, LastError: ptr(err.Error())})
		}
		p.Log.WarnContext(ctx, "outbox event failed", "event_id", ev.ID, "topic", ev.Topic, "retry", retried, "err", err)
		return err
	}
	return q.MarkOutboxProcessed(ctx, ev.ID)
}
