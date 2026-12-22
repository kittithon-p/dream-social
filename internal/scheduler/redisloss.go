package scheduler

import (
	"context"
	"errors"
	"log/slog"

	"github.com/redis/go-redis/v9"
)

// redisMarker lives in Redis for as long as Redis keeps its data.
const redisMarker = "dream-social:queue-marker"

// Requeue hands work that PostgreSQL believes to be queued in Redis back to be queued again.
type Requeue func(ctx context.Context) (int64, error)

// WatchRedis notices that Redis has lost its data: a marker it was given is gone. Everything that was only waiting in
// Redis would otherwise sit until its lease or the stale-task timeout (up to 30 minutes), so it is queued again at once.
// Doing this when nothing was lost is harmless (a task still in Redis is recognised by its id, and handlers accept a
// second delivery), which is what happens on the first start. The marker is written last: after a failure the next run
// tries again.
func WatchRedis(rdb redis.Cmdable, log *slog.Logger, requeue ...Requeue) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		present, err := rdb.Exists(ctx, redisMarker).Result()
		if err != nil || present == 1 {
			return err
		}
		var total int64
		var errs []error
		for _, f := range requeue {
			n, err := f(ctx)
			total += n
			errs = append(errs, err)
		}
		if err := errors.Join(errs...); err != nil {
			return err
		}
		if total > 0 {
			log.WarnContext(ctx, "Redis has lost its data: queued the waiting work again", "count", total)
		}
		return rdb.Set(ctx, redisMarker, 1, 0).Err()
	}
}
