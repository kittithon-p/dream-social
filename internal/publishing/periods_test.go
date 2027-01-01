package publishing

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// A blackout period or a holiday set over a post that is already scheduled does not stop it: it goes out at its time.
// Only new times are held to the period.
func TestAPeriodSetAfterSchedulingDoesNotStopThePost(t *testing.T) {
	for name, c := range map[string]struct {
		account, holiday, fails bool
	}{
		"blackout of the brand":                     {},
		"holiday of the brand":                      {holiday: true},
		"blackout of the account":                   {account: true},
		"retried inside the period after an outage": {fails: true},
		"retried on the holiday after an outage":    {holiday: true, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			clock := time.Now().UTC().Truncate(time.Second)
			e := newEnv(t, Options{Now: func() time.Time { return clock }})
			acct := e.account("mock", "")
			caption := "planned before the period"
			if c.fails {
				caption += " #mock:retry=1"
			}
			p := e.f.Post(t, pubtest.PostSpec{Brand: e.brand, Accounts: []store.SocialAccount{acct}, Caption: caption})
			tg, at := p.Targets[0].ID, clock.Add(48*time.Hour)
			schedule := func(post pubtest.Post, when time.Time) error {
				return e.tx(func(q *store.Queries) error {
					_, err := e.eng.Schedule(e.ctx, q, ScheduleInput{WorkspaceID: post.Post.WorkspaceID, BrandID: post.Post.BrandID, PostID: post.Post.ID,
						Mode: ModeAt, At: &when, ActorType: "user", ActorUserID: &e.f.UserID})
					return err
				})
			}
			if err := schedule(p, at); err != nil {
				t.Fatal(err)
			}

			bangkok, err := time.LoadLocation("Asia/Bangkok")
			if err != nil {
				t.Fatal(err)
			}
			rule := store.UpsertPostingRuleParams{WorkspaceID: e.f.WorkspaceID, BrandID: e.brand.ID, Timezone: "Asia/Bangkok", ReelsMinLeadMinutes: 45,
				DuplicateWindowDays: 30, BlockExpiredContent: true, Blackouts: json.RawMessage("[]"), Holidays: []pgtype.Date{}}
			if c.account {
				rule.SocialAccountID = &acct.ID
			}
			if c.holiday {
				y, m, d := at.In(bangkok).Date()
				rule.Holidays = []pgtype.Date{{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}}
			} else {
				rule.Blackouts = json.RawMessage(`[{"weekday":[],"from":"00:00","to":"00:00"}]`)
			}
			if _, err := e.q.UpsertPostingRule(e.ctx, rule); err != nil {
				t.Fatal(err)
			}

			// The period covers the time: no new post is planned there, and this one is not moved to another time inside it.
			if err := schedule(e.f.Post(t, e.spec(acct)), at); codeOf(err) != ErrCodeRuleViolation {
				t.Fatalf("a new post in the period: %v", err)
			}
			err = e.tx(func(q *store.Queries) error {
				_, err := e.eng.RescheduleTargets(e.ctx, q, e.f.WorkspaceID, []uuid.UUID{tg}, at.Add(time.Minute))
				return err
			})
			if codeOf(err) != ErrCodeRuleViolation {
				t.Fatalf("moved inside the period: %v", err)
			}

			clock = at.Add(time.Second)
			e.makeDue(tg)
			e.process(tg)
			if c.fails {
				e.expectJob(tg, JobRetryWait)
				clock = clock.Add(10 * time.Minute)
				e.makeDue(tg)
				e.process(tg)
			}
			got := e.expectTarget(tg, StatusPublished)
			e.expectPost(p.Post.ID, "PUBLISHED")
			if got.ScheduledAt == nil || !got.ScheduledAt.Equal(at) {
				t.Fatalf("scheduled time %v, want %v", got.ScheduledAt, at)
			}
			if e.mock.PublishCalls(ProviderKey(tg)) == 0 {
				t.Fatal("the provider was not called")
			}
		})
	}
}

func codeOf(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
