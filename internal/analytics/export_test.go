package analytics

import (
	"context"
	"time"
)

// FromFullHistory is Posts computed from every snapshot, the way BestTimes reads them: the reference for Posts.
func (r *Reports) FromFullHistory(ctx context.Context, f Filter) ([]*Post, error) {
	posts, err := r.load(ctx, f, f.From.Add(-collectWindow-24*time.Hour))
	if err != nil {
		return nil, err
	}
	for _, p := range posts {
		p.inPeriod(f.From)
		p.history = nil
	}
	return posts, nil
}
