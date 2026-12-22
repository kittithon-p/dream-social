package analytics_test

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/analytics"
	"github.com/kittithon-p/dream-social/internal/social"
)

// Posts lets the database find the ends of a period. The reference reads the full history and computes them in Go. Both
// must give the same numbers, whatever is missing from the snapshots.
func TestPostsMatchesTheFullHistory(t *testing.T) {
	f := newFx(t)
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: reproducible test data
	columns := []string{"impressions", "reach", "views", "likes", "comments", "shares", "saves", "link_clicks", "video_views", "watch_time_ms", "engagements"}
	for _, provider := range []string{social.Facebook, social.YouTube} {
		account := f.Account(t, f.brand, provider, "live")
		for range 25 {
			// Published from 80 days before to 9 days before "now", at any hour (brand days differ from UTC days).
			target := f.published(t, account, 9*24*time.Hour+time.Duration(rng.IntN(71*24))*time.Hour)
			day := f.now.AddDate(0, 0, -85+rng.IntN(20))
			for range rng.IntN(25) { // some targets have no snapshot at all
				day = day.AddDate(0, 0, 1+rng.IntN(3))
				args := []any{target, day.Format(time.DateOnly), rng.IntN(4) == 0}
				for range columns {
					var v any
					if rng.IntN(10) < 6 {
						v = rng.IntN(1000) // not rising: numbers can be taken back
					}
					args = append(args, v)
				}
				f.Exec(t, `INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, is_simulated,
					impressions, reach, views, likes, comments, shares, saves, link_clicks, video_views, watch_time_ms, engagements)
					SELECT workspace_id, brand_id, id, social_account_id, $2::date, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
					FROM post_targets WHERE id = $1 ON CONFLICT DO NOTHING`, args...)
			}
		}
	}
	ctx := context.Background()
	compared, numbers := 0, 0
	for _, approved := range []bool{false, true} {
		r := &analytics.Reports{Pool: f.Pool, YouTubeApproved: approved}
		for round := range 40 {
			from := f.now.Truncate(24*time.Hour).AddDate(0, 0, -rng.IntN(90))
			filter := analytics.Filter{WorkspaceID: f.WorkspaceID, From: from, To: from.AddDate(0, 0, rng.IntN(60)), Simulated: round%4 == 0}
			if round%3 == 0 {
				filter.Brands = []uuid.UUID{f.brand.ID}
			}
			want, err := r.FromFullHistory(ctx, filter)
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.Posts(ctx, filter)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(want) {
				t.Fatalf("%d posts, want %d", len(got), len(want))
			}
			for i := range got {
				if !reflect.DeepEqual(got[i], want[i]) {
					t.Fatalf("approved=%v %s..%s:\n got %+v %s\nwant %+v %s", approved, filter.From.Format(time.DateOnly), filter.To.Format(time.DateOnly),
						got[i], show2(got[i].Metrics), want[i], show2(want[i].Metrics))
				}
				compared++
				for _, v := range got[i].Metrics {
					if v != nil {
						numbers++
					}
				}
			}
		}
	}
	if compared < 500 || numbers < 2000 {
		t.Fatalf("the data says too little: %d posts, %d numbers compared", compared, numbers)
	}
}

func show2(v analytics.Values) string {
	b, _ := json.Marshal(v)
	return string(b)
}
