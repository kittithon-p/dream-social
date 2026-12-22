package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/store"
)

// Retention follows the platforms' terms (see README.md).
const (
	// DefaultRetentionDays is how long snapshots are kept when nothing shorter applies.
	DefaultRetentionDays = 730
	// MinRetentionDays is the shortest accepted setting.
	MinRetentionDays = 30
	// linkedInRetentionDays is LinkedIn's limit for organization social activity data.
	linkedInRetentionDays = 180
	// disconnectGrace keeps the history of a disconnected account for a few days (YouTube allows seven).
	disconnectGrace = 6 * 24 * time.Hour
	// youTubeVerifyWithin is how recently a video must have been seen for its statistics to be kept; youTubeRecheckAfter
	// leaves a few days to succeed.
	youTubeVerifyWithin = 30 * 24 * time.Hour
	youTubeRecheckAfter = 25 * 24 * time.Hour
)

// CleanupExpired deletes snapshots that may not be kept: older than the retention period (LinkedIn at most 180 days), of
// disconnected accounts and brands, of posts the platform no longer has, of YouTube videos not verified for 30 days, and
// of Pinterest unless the operator opted in. It makes no platform calls and runs whether or not collection is enabled.
// The scheduler calls it daily or more often. It returns the number of rows deleted.
func (c *Collector) CleanupExpired(ctx context.Context) (int64, error) {
	q := store.New(c.Pool)
	now := c.now().UTC()
	days := c.Options.RetentionDays
	if days == 0 {
		days = DefaultRetentionDays
	}
	if days < MinRetentionDays {
		return 0, fmt.Errorf("analytics: a retention of %d days is refused (at least %d): a typo here deletes the history", days, MinRetentionDays)
	}
	date := func(days int) pgtype.Date {
		return pgtype.Date{Time: now.Truncate(24*time.Hour).AddDate(0, 0, -days), Valid: true}
	}
	before, linkedIn := date(days), date(min(days, linkedInRetentionDays))
	steps := []func() (int64, error){
		func() (int64, error) { return q.AnlCleanupDisconnectedPosts(ctx, now.Add(-disconnectGrace)) },
		func() (int64, error) { return q.AnlCleanupDisconnectedAccounts(ctx, now.Add(-disconnectGrace)) },
		func() (int64, error) { return q.AnlCleanupGonePosts(ctx) },
		func() (int64, error) {
			return q.AnlCleanupOldPosts(ctx, store.AnlCleanupOldPostsParams{LinkedinBefore: linkedIn, Before: before})
		},
		func() (int64, error) {
			return q.AnlCleanupOldAccounts(ctx, store.AnlCleanupOldAccountsParams{LinkedinBefore: linkedIn, Before: before})
		},
		func() (int64, error) { return q.AnlCleanupUnverifiedYouTube(ctx, now.Add(-youTubeVerifyWithin)) },
	}
	if !c.Options.CollectPinterest {
		steps = append(steps, func() (int64, error) { return q.AnlCleanupPinterest(ctx) })
	}
	var total int64
	for _, step := range steps {
		n, err := step()
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
