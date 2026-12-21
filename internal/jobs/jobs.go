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
	"github.com/kittithon-p/dream-social/internal/store"
)

// Handlers maps topics to handlers.
func Handlers(keys *security.Keyring, mailer mail.Sender) map[string]outbox.Handler {
	return map[string]outbox.Handler{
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
}

// RetryDelay is exponential backoff with full jitter: base 10s, capped at 1h.
func RetryDelay(n int, _ error, _ *asynq.Task) time.Duration {
	ceiling := 10 * time.Second << min(n, 9)
	if ceiling > time.Hour {
		ceiling = time.Hour
	}
	return ceiling/2 + time.Duration(rand.Int64N(int64(ceiling/2)+1)) //nolint:gosec // G404: jitter, not a secret
}
