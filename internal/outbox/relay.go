package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/store"
)

// webhookBatch is how much webhook work one relay pass hands over.
const webhookBatch = 20

// Enqueuer is the subset of *asynq.Client the relay needs.
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// Relay moves due outbox events into Asynq. Several relays may run: FOR UPDATE SKIP LOCKED prevents double claims and
// the Asynq TaskID (= event id) deduplicates while a task is still in Redis.
type Relay struct {
	Pool        *pgxpool.Pool
	Queue       Enqueuer
	Log         *slog.Logger
	BatchSize   int32
	MaxAttempts int32
	TaskRetries int
}

// RelayOnce dispatches one batch and returns how many events were handed to Asynq.
func (r *Relay) RelayOnce(ctx context.Context) (int, error) {
	dispatched := 0
	err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		events, err := q.ClaimOutboxBatch(ctx, r.BatchSize)
		if err != nil {
			return err
		}
		webhooks, err := q.ClaimOutboxWebhookBatch(ctx, min(r.BatchSize, webhookBatch))
		if err != nil {
			return err
		}
		events = append(events, webhooks...)
		for _, ev := range events {
			payload, _ := json.Marshal(TaskPayload{EventID: ev.ID})
			opts := []asynq.Option{asynq.TaskID(ev.ID.String()), asynq.MaxRetry(r.TaskRetries), asynq.Queue(QueueFor(ev.Topic)),
				asynq.Timeout(timeoutFor(ev.Topic))}
			// A webhook delivery can put itself off (Later) and is then queued again under the same id, which a
			// retained finished task would block.
			if QueueFor(ev.Topic) != QueueWebhooks {
				opts = append(opts, asynq.Retention(24*time.Hour))
			}
			_, err := r.Queue.EnqueueContext(ctx, asynq.NewTask(TaskType, payload), opts...)
			switch {
			case err == nil, errors.Is(err, asynq.ErrTaskIDConflict):
				if err := q.MarkOutboxDispatched(ctx, ev.ID); err != nil {
					return err
				}
				dispatched++
			default:
				backoff := time.Duration(1<<min(ev.Attempts, 10)) * time.Second
				r.Log.WarnContext(ctx, "outbox enqueue failed", "event_id", ev.ID, "err", err)
				if err := q.MarkOutboxRetry(ctx, store.MarkOutboxRetryParams{ID: ev.ID, LastError: ptr(err.Error()), AvailableAt: time.Now().Add(backoff), MaxAttempts: r.MaxAttempts}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return dispatched, err
}

// RequeueStale hands events back to the relay when they were dispatched long ago but never processed — the signature
// of a Redis restart that lost queued tasks.
func (r *Relay) RequeueStale(ctx context.Context, olderThan time.Duration) (int64, error) {
	before := time.Now().Add(-olderThan)
	return store.New(r.Pool).RequeueStaleDispatched(ctx, &before)
}

// QueueFor maps a topic to an Asynq queue.
func QueueFor(topic string) string {
	switch topic {
	case TopicEmailSend:
		return "critical"
	case TopicMediaTranscode:
		return QueueMedia
	case "media.clean": // behind everything that sends posts and mail
		return "low"
	case "webhook.event", "webhook.deliver", "automation.webhook":
		return QueueWebhooks
	default:
		return "default"
	}
}

// timeoutFor limits one attempt. Video conversions run long but must end before RequeueStale (30 minutes) would hand
// the event out again.
func timeoutFor(topic string) time.Duration {
	if topic == TopicMediaTranscode || topic == "media.clean" { // a large video is copied twice
		return 29 * time.Minute
	}
	return 2 * time.Minute
}

func ptr[T any](v T) *T { return &v }
