// Package jobs registers the outbox topic handlers executed by the worker.
package jobs

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/hibiken/asynq"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Registrar adds module outbox handlers (e.g. media.Service.RegisterHandlers).
type Registrar interface {
	RegisterHandlers(m map[string]outbox.Handler)
}

// Handlers maps topics to handlers. Extra registrars add module handlers.
func Handlers(keys *security.Keyring, mailer mail.Sender, extra ...Registrar) map[string]outbox.Handler {
	m := map[string]outbox.Handler{
		outbox.TopicEmailSend: func(ctx context.Context, ev store.OutboxEvent) error {
			m, err := outbox.DecodeEmail(keys, ev.Payload)
			if err != nil {
				return err
			}
			sendCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()
			return mailer.Send(sendCtx, m)
		},
	}
	for _, r := range extra {
		r.RegisterHandlers(m)
	}
	return m
}

// Register mounts every Asynq task type on mux: outbox events and publishing jobs (publishing.TaskType carries a
// publishing_jobs id; the engine claims the job row, so duplicate deliveries are harmless).
func Register(mux *asynq.ServeMux, proc *outbox.Processor, engine *publishing.Engine) {
	mux.HandleFunc(outbox.TaskType, proc.ProcessTask)
	if engine != nil {
		mux.HandleFunc(publishing.TaskType, engine.ProcessTask)
	}
}

// RetryDelay is exponential backoff with full jitter: base 10s, capped at 1h.
func RetryDelay(n int, _ error, _ *asynq.Task) time.Duration {
	ceiling := 10 * time.Second << min(n, 9)
	if ceiling > time.Hour {
		ceiling = time.Hour
	}
	return ceiling/2 + time.Duration(rand.Int64N(int64(ceiling/2)+1)) //nolint:gosec // G404: jitter, not a secret
}
