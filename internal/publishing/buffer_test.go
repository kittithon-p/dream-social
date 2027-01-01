package publishing

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/publishing/pubtest"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/buffer"
	"github.com/kittithon-p/dream-social/internal/social/buffer/buffertest"
	"github.com/kittithon-p/dream-social/internal/social/instagram"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
	"github.com/kittithon-p/dream-social/internal/store"
)

// bufferEnv is an engine with the Buffer adapter against the fake, one connected channel and an adapter clock that
// the test can move.
type bufferEnv struct {
	*env
	s       *buffertest.Server
	account store.SocialAccount
	ahead   time.Duration // how far the adapter's clock is ahead
}

func newBufferEnv(t *testing.T, more ...social.Provider) *bufferEnv {
	t.Helper()
	s := buffertest.New(t)
	b := &bufferEnv{s: s}
	cfg := adapterkit.Config{BaseURL: s.URL, PollInterval: time.Millisecond, Now: func() time.Time { return time.Now().Add(b.ahead) }}
	b.env = newEnv(t, Options{RealPublishingEnabled: true}, append([]social.Provider{buffer.New(social.BufferIG, cfg, s.Client)}, more...)...)
	b.eng.media = &cleaningMedia{}
	b.account = b.env.account(social.BufferIG, "live")
	s.Channels = []*buffertest.Channel{buffertest.Instagram(b.account.ExternalAccountID, "org1", "bakery")}
	b.key(b.account, "api_key", s.Key)
	return b
}

func (b *bufferEnv) key(a store.SocialAccount, authType, token string) {
	b.t.Helper()
	if err := (KeyringCredentials{Keys: b.keys}).SaveCredential(b.ctx, b.q, b.f.WorkspaceID, a.ID, authType, social.Credential{AccessToken: token}); err != nil {
		b.t.Fatal(err)
	}
}

// picturePost creates a post with one picture, queued to go out now.
func (b *bufferEnv) picturePost(spec pubtest.PostSpec) pubtest.Post {
	b.t.Helper()
	p := b.f.Post(b.t, spec)
	var asset uuid.UUID
	if err := b.f.Pool.QueryRow(b.ctx, `INSERT INTO media_assets (workspace_id, brand_id, kind, purpose, status, storage_driver, bucket, storage_key, original_name, mime_type, size_bytes, width, height, metadata_cleaned_at)
		VALUES ($1, $2, 'image', 'image', 'ready', 'local', 'b', 'images/' || gen_random_uuid(), 'a.jpg', 'image/jpeg', 1, 1080, 1080, now()) RETURNING id`, b.f.WorkspaceID, b.brand.ID).Scan(&asset); err != nil {
		b.t.Fatal(err)
	}
	b.f.Exec(b.t, "INSERT INTO post_media (workspace_id, brand_id, post_version_id, media_asset_id, position) VALUES ($1, $2, $3, $4, 0)", b.f.WorkspaceID, b.brand.ID, p.Version.ID, asset)
	b.publishNow(p)
	return p
}

func (b *bufferEnv) one() uuid.UUID {
	b.t.Helper()
	return b.picturePost(b.spec(b.account)).Targets[0].ID
}

// next runs the target's job again, without waiting for its time.
func (b *bufferEnv) next(id uuid.UUID) {
	b.t.Helper()
	b.makeDue(id)
	b.process(id)
}

func (b *bufferEnv) resend(id uuid.UUID) {
	b.t.Helper()
	if err := b.tx(func(q *store.Queries) error {
		return b.eng.RetryTarget(WithHumanDecision(b.ctx), q, b.f.WorkspaceID, id)
	}); err != nil {
		b.t.Fatal(err)
	}
	b.next(id)
}

func (b *bufferEnv) creates(want int) {
	b.t.Helper()
	if got := b.s.Count("createPost"); got != want {
		b.t.Fatalf("createPost asked %d times, want %d: %v", got, want, b.s.Requests())
	}
}

// waitsLong checks that the next look at Buffer is minutes away: a free account has few requests a day.
func (b *bufferEnv) waitsLong(id uuid.UUID) {
	b.t.Helper()
	if j := b.job(id); j.RunAt.Before(time.Now().Add(4 * time.Minute)) {
		b.t.Fatalf("next check at %v", j.RunAt)
	}
}

func lostCreate(stored bool, times int) func(string, int) (*buffertest.Reply, bool) {
	return func(op string, n int) (*buffertest.Reply, bool) {
		if op == "createPost" && n <= times {
			return &buffertest.Reply{Drop: true}, stored
		}
		return nil, false
	}
}

func TestBufferPostIsPublishedOnce(t *testing.T) {
	b := newBufferEnv(t)
	id := b.one()
	b.process(id)
	got := b.expectTarget(id, StatusPublished)
	if deref(got.ExternalPostID) != "post1" || deref(got.ExternalUrl) != "https://www.instagram.com/p/post1/" {
		t.Fatal(deref(got.ExternalPostID), deref(got.ExternalUrl))
	}
	b.creates(1)
}

func TestBufferLostAnswerIsFoundOnTheThirdLook(t *testing.T) {
	b := newBufferEnv(t)
	b.s.Override, b.s.HideLists = lostCreate(true, 1), 2
	id := b.one()
	b.process(id) // publish and the first look
	got := b.expectTarget(id, StatusUnknown)
	if code := deref(got.LastErrorCode); code != social.CodeResendNeedsConfirmation {
		t.Fatal(code)
	}
	b.waitsLong(id)
	b.next(id) // the second look
	b.expectTarget(id, StatusUnknown)
	b.next(id)
	if got := b.expectTarget(id, StatusPublished); deref(got.ExternalPostID) != "post1" {
		t.Fatal(deref(got.ExternalPostID))
	}
	b.creates(1)
}

func TestBufferLostAnswerNeverListedWaitsForAPerson(t *testing.T) {
	b := newBufferEnv(t)
	b.s.Override = lostCreate(false, 1)
	id := b.one()
	b.process(id)
	b.ahead = 20 * time.Minute
	b.next(id)
	got := b.expectTarget(id, StatusUnknown)
	if code := deref(got.LastErrorCode); code != social.CodeResendNeedsConfirmation {
		t.Fatal(code)
	}
	b.expectJob(id, JobFailed)
	b.creates(1)
	b.resend(id)
	b.expectTarget(id, StatusPublished)
	b.creates(2)
	if len(b.s.Uploads) != 2 || slices.Equal(b.s.Posts[0].Assets, []string{"asset1"}) {
		t.Fatalf("the second request must take new files: %v", b.s.Posts[0].Assets)
	}
}

func TestBufferErrorAfterUnknownFailsWithoutASecondPost(t *testing.T) {
	b := newBufferEnv(t)
	b.s.NewStatus = "sending"
	id := b.one()
	b.process(id)
	b.expectTarget(id, StatusUnknown)
	b.waitsLong(id)
	b.s.Lock(func() { b.s.Posts[0].Status, b.s.Posts[0].Error = "error", "Instagram refused the picture" })
	b.next(id)
	if b.job(id).Status == JobQueued {
		b.process(id)
	}
	got := b.expectTarget(id, StatusFailed)
	if reason := deref(got.StatusReason); !strings.Contains(reason, "Instagram refused the picture") {
		t.Fatal(reason)
	}
	b.creates(1)
}

func TestBufferRefusedLookupsAfterCreateNeverFail(t *testing.T) {
	for _, status := range []int{429, 401} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			b := newBufferEnv(t)
			b.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
				if op == "post" {
					return &buffertest.Reply{Status: status}, false
				}
				return nil, false
			}
			id := b.one()
			b.f.Exec(t, "UPDATE publishing_jobs SET attempt_count = max_attempts - 1 WHERE post_target_id = $1", id)
			b.process(id)
			b.expectTarget(id, StatusUnknown)
			b.next(id)
			b.expectTarget(id, StatusUnknown)
			b.creates(1)
		})
	}
}

func TestBufferPostIDThatCannotBeSaved(t *testing.T) {
	b := newBufferEnv(t)
	b.f.Exec(t, `CREATE FUNCTION refuse_post_id() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.provider_state ? 'post_id' AND NOT OLD.provider_state ? 'post_id' THEN RAISE EXCEPTION 'refused'; END IF; RETURN NEW; END $$`)
	b.f.Exec(t, "CREATE TRIGGER refuse_post_id BEFORE UPDATE ON publishing_attempts FOR EACH ROW EXECUTE FUNCTION refuse_post_id()")
	id := b.one()
	b.process(id)
	b.expectTarget(id, StatusPublished)
	b.creates(1)
}

func TestBufferSuccessWithErrorsInOneAnswer(t *testing.T) {
	b := newBufferEnv(t)
	b.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
		if op != "createPost" {
			return nil, false
		}
		return &buffertest.Reply{Status: 200, Body: `{"data":{"createPost":{"__typename":"PostActionSuccess","post":{"id":"post1"}}},"errors":[{"message":"x","extensions":{"code":"UNEXPECTED"}}]}`}, true
	}
	id := b.one()
	b.process(id)
	b.expectTarget(id, StatusPublished)
	b.creates(1)
}

func TestBufferPostWaitingForApprovalStaysUnknown(t *testing.T) {
	b := newBufferEnv(t)
	b.s.NewStatus = "needs_approval"
	id := b.one()
	b.process(id)
	got := b.expectTarget(id, StatusUnknown)
	if code := deref(got.LastErrorCode); code != buffer.CodeApproval || deref(got.StatusReasonCode) != buffer.CodeApproval {
		t.Fatal(code, deref(got.StatusReasonCode))
	}
	b.expectJob(id, JobFailed)
	b.creates(1)
}

func TestBufferSameTextTwiceFindsItsOwnPost(t *testing.T) {
	b := newBufferEnv(t)
	b.s.Override, b.s.HideLists = lostCreate(true, 2), 2
	b.f.Exec(t, "UPDATE posting_rules SET duplicate_window_days = 0")
	spec := b.spec(b.account)
	spec.Caption = "the same words"
	first := b.picturePost(spec).Targets[0].ID
	second := b.picturePost(spec).Targets[0].ID
	b.process(first)
	b.process(second)
	b.next(second)
	b.next(first)
	if got := b.expectTarget(first, StatusPublished); deref(got.ExternalPostID) != "post1" {
		t.Fatal(deref(got.ExternalPostID))
	}
	if got := b.expectTarget(second, StatusPublished); deref(got.ExternalPostID) != "post2" {
		t.Fatal(deref(got.ExternalPostID))
	}
	b.creates(2)
}

func TestBufferChannelAndKeyProblems(t *testing.T) {
	cases := []struct {
		name    string
		change  func(s *buffertest.Server)
		reason  string
		flagged bool
	}{
		{"disconnected", func(s *buffertest.Server) { s.Channels[0].Disconnected = true }, buffer.CodeChannelLost, true},
		{"locked", func(s *buffertest.Server) { s.Channels[0].Locked = true }, buffer.CodeChannelLost, true},
		{"key refused", func(s *buffertest.Server) { s.Key = "a new key" }, buffer.CodeKeyRefused, true},
		{"permission gone", func(s *buffertest.Server) { s.Missing = []string{"posts:write"} }, buffer.CodeKeyScope, true},
		{"queue paused", func(s *buffertest.Server) { s.Channels[0].QueuePaused = true }, buffer.CodeQueuePaused, false},
		{"daily limit", func(s *buffertest.Server) { s.AtLimit = true }, buffer.CodeDailyLimit, false},
		{"personal profile", func(s *buffertest.Server) { s.Channels[0].Type = "profile" }, buffer.CodeNotAutomatic, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := newBufferEnv(t)
			id := b.one()
			c.change(b.s)
			b.process(id)
			got := b.expectTarget(id, StatusFailed)
			if code := deref(got.StatusReasonCode); code != c.reason {
				t.Fatal(code, deref(got.StatusReason))
			}
			a, err := b.q.GetSocialAccountByID(b.ctx, b.account.ID)
			if err != nil {
				t.Fatal(err)
			}
			if flagged := a.Status == "needs_reconnect"; flagged != c.flagged || flagged && deref(a.LastErrorCode) != c.reason {
				t.Fatal(a.Status, deref(a.LastErrorCode))
			}
			if got := b.s.Count("createPost"); c.name != "permission gone" && got != 0 {
				t.Fatal("sent", b.s.Requests())
			}
		})
	}
}

// TestBufferAndDirectInstagramInOnePost: each goes its own way, and one failing leaves the other alone.
func TestBufferAndDirectInstagramInOnePost(t *testing.T) {
	for _, paused := range []bool{false, true} {
		t.Run(fmt.Sprint("buffer paused ", paused), func(t *testing.T) {
			ig := pt.New(t)
			direct := instagram.New(instagram.Config{ClientID: "app1", ClientSecret: "s", BaseURL: ig.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, ig.Client)
			b := newBufferEnv(t, direct)
			other := b.env.account(social.Instagram, "live")
			b.key(other, "oauth2", "ig-token-123456")
			id := other.ExternalAccountID
			ig.On("GET", "/v27.0/"+id+"/content_publishing_limit", pt.Reply(200, map[string]any{"data": []any{}}))
			ig.On("POST", "/v27.0/"+id+"/media", pt.Reply(200, map[string]any{"id": "c1"}))
			ig.On("GET", "/v27.0/c1", pt.Reply(200, map[string]any{"status_code": "FINISHED"}))
			ig.On("POST", "/v27.0/"+id+"/media_publish", pt.Reply(200, map[string]any{"id": "m1"}))
			ig.On("GET", "/v27.0/m1", pt.Reply(200, map[string]any{"id": "m1", "permalink": "https://www.instagram.com/p/m1/"}))
			if paused {
				b.s.Channels[0].QueuePaused = true
			}
			post := b.picturePost(b.spec(other, b.account))
			b.process(post.Targets[0].ID)
			b.process(post.Targets[1].ID)
			b.expectTarget(post.Targets[0].ID, StatusPublished)
			if paused {
				b.expectTarget(post.Targets[1].ID, StatusFailed)
				b.creates(0)
			} else {
				b.expectTarget(post.Targets[1].ID, StatusPublished)
				b.creates(1)
			}
			if n := ig.Count("POST", "/v27.0/"+id+"/media_publish"); n != 1 {
				t.Fatal("instagram published", n)
			}
		})
	}
}
