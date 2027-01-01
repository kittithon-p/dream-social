package buffer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/buffer/buffertest"
)

// run is one post target going to the fake: its provider state is kept between calls as the engine keeps it.
type run struct {
	t     *testing.T
	s     *buffertest.Server
	p     *Provider
	cred  social.Credential
	req   social.PublishRequest
	state map[string]any
	fail  func(state map[string]any) error // makes a checkpoint fail
}

func newRun(t *testing.T, media ...social.Media) *run {
	t.Helper()
	s := buffertest.New(t)
	if len(media) == 0 {
		media = []social.Media{image("m1", "jpeg bytes")}
	}
	return &run{t: t, s: s, cred: social.Credential{AccessToken: s.Key}, state: map[string]any{},
		p:   New(social.BufferIG, adapterkit.Config{BaseURL: s.URL, PollInterval: time.Millisecond}, s.Client),
		req: social.PublishRequest{Account: social.Account{ID: "a1", ExternalAccountID: "ch1"}, Format: "feed", Caption: "hello", Media: media}}
}

func medium(kind, mime, id, body string) social.Media {
	return social.Media{AssetID: id, Kind: kind, MimeType: mime, SizeBytes: int64(len(body)),
		Open: func(context.Context) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(body)), nil }}
}

func image(id, body string) social.Media { return medium("image", "image/jpeg", id, body) }
func video(id, body string) social.Media { return medium("video", "video/mp4", id, body) }

// roundTrip is what storing the state as JSON does to it.
func roundTrip(v map[string]any) map[string]any {
	b, _ := json.Marshal(v)
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	return out
}

func (r *run) request() social.PublishRequest {
	req := r.req
	req.PriorState = roundTrip(r.state)
	req.Checkpoint = func(_ context.Context, v map[string]any) error {
		if r.fail != nil {
			if err := r.fail(v); err != nil {
				return err
			}
		}
		r.state = roundTrip(v)
		return nil
	}
	return req
}

func (r *run) publish() (social.PublishResult, error) {
	res, err := r.p.Publish(context.Background(), r.cred, r.request())
	r.settled()
	return res, err
}

// settled waits until the fake has let go of a request whose connection it cut: the adapter returns before that, and a
// test that then reads or changes the stored posts would race with it.
func (r *run) settled() { r.s.Lock(func() {}) }

// again is a person choosing to send the target once more: the engine stamps resend_for.
func (r *run) again() (social.PublishResult, error) {
	r.state[social.StateResendFor] = r.state[social.StateCreateSent]
	return r.publish()
}

func (r *run) reconcile() (social.ReconcileResult, error) {
	res, err := r.p.Reconcile(context.Background(), r.cred, r.request())
	r.settled()
	return res, err
}

func wantErr(t *testing.T, err error, kind social.ErrorKind, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %s %s", kind, code)
	}
	if e := social.AsError(err); e.Kind != kind || e.Code != code {
		t.Fatalf("got %s %s (%v), want %s %s", e.Kind, e.Code, err, kind, code)
	}
}

func TestPublishTypes(t *testing.T) {
	alt := image("m1", "one")
	alt.AltText = "a loaf of bread"
	cases := []struct {
		name, format string
		media        []social.Media
		options      map[string]any
		kind         string
		share        bool
		text         any
		assets       string
	}{
		{"image", "feed", []social.Media{alt}, nil, "post", true, "hello",
			`[{"image":{"id":"asset1","metadata":{"altText":"a loaf of bread"}}}]`},
		{"carousel", "feed", []social.Media{image("m1", "one"), image("m2", "two")}, nil, "post", true, "hello",
			`[{"image":{"id":"asset1"}},{"image":{"id":"asset2"}}]`},
		{"feed video", "feed", []social.Media{video("m1", "mp4")}, nil, "reel", true, "hello", `[{"video":{"id":"asset1"}}]`},
		{"reel kept off the feed", social.FormatReel, []social.Media{video("m1", "mp4")}, map[string]any{"share_to_feed": false}, "reel", false, "hello",
			`[{"video":{"id":"asset1"}}]`},
		{"story", social.FormatStory, []social.Media{image("m1", "one")}, nil, "story", false, nil, `[{"image":{"id":"asset1"}}]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRun(t, c.media...)
			r.req.Format, r.req.Options = c.format, c.options
			got, err := r.publish()
			if err != nil {
				t.Fatal(err)
			}
			if got.ExternalID != "post1" || got.URL != "https://www.instagram.com/p/post1/" || got.PublishedAt.IsZero() {
				t.Fatalf("result %+v", got)
			}
			in := r.s.Posts[0].Input
			meta := in["metadata"].(map[string]any)["instagram"].(map[string]any)
			assets, _ := json.Marshal(in["assets"])
			if in["schedulingType"] != "automatic" || in["mode"] != "shareNow" || in["channelId"] != "ch1" || in["text"] != c.text ||
				meta["type"] != c.kind || meta["shouldShareToFeed"] != c.share || string(assets) != c.assets {
				t.Fatalf("createPost input %v, assets %s", in, assets)
			}
			if r.s.Count("createPost") != 1 || r.s.Count("upload") != len(c.media) {
				t.Fatalf("requests %v", r.s.Requests())
			}
			if u := r.s.Uploads[0]; u.Org != "org1" || u.Parts != 1 || !strings.HasPrefix(u.Filename, "m1.") {
				t.Fatalf("upload %+v", u)
			}
		})
	}
}

func TestLargeFileGoesInParts(t *testing.T) {
	body := "0123456789abcdefghij-klm"
	r := newRun(t, video("m1", body))
	r.p.singleMax, r.p.partSize = 10, 7
	if _, err := r.publish(); err != nil {
		t.Fatal(err)
	}
	if u := r.s.Uploads[0]; u.Parts != 4 || !bytes.Equal(u.Bytes, []byte(body)) || u.Size != int64(len(body)) {
		t.Fatalf("upload %d parts %q", u.Parts, u.Bytes)
	}
}

func TestChannelRefusedBeforeAnythingIsSent(t *testing.T) {
	cases := []struct {
		name   string
		change func(s *buffertest.Server)
		kind   social.ErrorKind
		code   string
	}{
		{"disconnected", func(s *buffertest.Server) { s.Channels[0].Disconnected = true }, social.AuthExpired, CodeChannelLost},
		{"locked", func(s *buffertest.Server) { s.Channels[0].Locked = true }, social.AuthExpired, CodeChannelLost},
		{"removed", func(s *buffertest.Server) { s.Channels = nil }, social.AuthExpired, CodeChannelLost},
		{"queue paused", func(s *buffertest.Server) { s.Channels[0].QueuePaused = true }, social.Permanent, CodeQueuePaused},
		{"daily limit", func(s *buffertest.Server) { s.AtLimit = true }, social.Permanent, CodeDailyLimit},
		{"personal profile", func(s *buffertest.Server) { s.Channels[0].Type = "profile" }, social.Permanent, CodeNotAutomatic},
		{"key refused", func(s *buffertest.Server) { s.Key = "another" }, social.AuthExpired, CodeKeyRefused},
		{"rate limited", func(s *buffertest.Server) {
			s.Override = func(string, int) (*buffertest.Reply, bool) {
				return &buffertest.Reply{Status: 429, Header: map[string]string{"Retry-After": "60"}, Body: `{}`}, false
			}
		}, social.RateLimited, "rate_limited"},
		{"no answer", func(s *buffertest.Server) {
			s.Override = func(string, int) (*buffertest.Reply, bool) { return &buffertest.Reply{Drop: true}, false }
		}, social.Retryable, "connection_failed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRun(t)
			c.change(r.s)
			_, err := r.publish()
			if c.name == "no answer" {
				if e := social.AsError(err); e.Kind != social.Retryable {
					t.Fatalf("got %s %s", e.Kind, e.Code)
				}
			} else {
				wantErr(t, err, c.kind, c.code)
			}
			if r.s.Count("upload")+r.s.Count("createPost") != 0 || r.state[social.StateCreateSent] != nil {
				t.Fatalf("sent something: %v", r.s.Requests())
			}
		})
	}
}

func TestUploadErrors(t *testing.T) {
	cases := []struct {
		name  string
		reply buffertest.Reply
		kind  social.ErrorKind
		code  string
	}{
		{"scope", buffertest.Reply{Status: 403, Body: `{"error":"insufficient_scope"}`}, social.AuthExpired, CodeKeyScope},
		{"too large", buffertest.Reply{Status: 413}, social.Permanent, "media_rejected"},
		{"bad type", buffertest.Reply{Status: 415}, social.Permanent, "media_rejected"},
		{"rate", buffertest.Reply{Status: 429}, social.RateLimited, "rate_limited"},
		{"server", buffertest.Reply{Status: 502}, social.Retryable, "upload_failed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRun(t)
			r.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
				if op == "upload" {
					return &c.reply, false
				}
				return nil, false
			}
			_, err := r.publish()
			wantErr(t, err, c.kind, c.code)
			if r.s.Count("createPost") != 0 {
				t.Fatal("createPost sent")
			}
		})
	}
}

// TestCreatePostAnswers is the closed list: only these answers prove that nothing was created.
func TestCreatePostAnswers(t *testing.T) {
	typed := func(name string) buffertest.Reply {
		return buffertest.Reply{Status: 200, Body: `{"data":{"createPost":{"__typename":"` + name + `","message":"no"}}}`}
	}
	coded := func(status int, code, path string) buffertest.Reply {
		return buffertest.Reply{Status: status, Body: `{"errors":[{"message":"x","path":` + path + `,"extensions":{"code":"` + code + `"}}]}`}
	}
	cases := []struct {
		name  string
		reply buffertest.Reply
		kind  social.ErrorKind
		code  string
	}{
		// Nothing was created.
		{"invalid input", typed("InvalidInputError"), social.Permanent, CodeRejected},
		{"not found", typed("NotFoundError"), social.Permanent, CodeRejected},
		{"limit", typed("LimitReachedError"), social.Permanent, CodeLimitReached},
		{"unauthorized", typed("UnauthorizedError"), social.AuthExpired, CodeKeyRefused},
		{"http 400", buffertest.Reply{Status: 400, Body: `{}`}, social.Permanent, CodeRejected},
		{"http 401", buffertest.Reply{Status: 401}, social.AuthExpired, CodeKeyRefused},
		{"http 403", buffertest.Reply{Status: 403}, social.Permanent, CodeRejected},
		{"http 413", buffertest.Reply{Status: 413}, social.Permanent, CodeRejected},
		{"http 429", buffertest.Reply{Status: 429}, social.RateLimited, "rate_limited"},
		{"rate limit with 200", coded(200, "RATE_LIMIT_EXCEEDED", `["createPost"]`), social.RateLimited, "rate_limited"},
		{"unauthorized with 200", coded(200, "UNAUTHORIZED", `null`), social.AuthExpired, CodeKeyRefused},
		{"scope", coded(200, "INSUFFICIENT_SCOPE", `null`), social.AuthExpired, CodeKeyScope},
		{"forbidden", coded(200, "FORBIDDEN", `null`), social.Permanent, CodeRejected},
		{"not found code", coded(200, "NOT_FOUND", `["createPost"]`), social.Permanent, CodeRejected},
		// Everything else may have created it.
		{"unexpected type", typed("UnexpectedError"), social.Unknown, social.CodeResendNeedsConfirmation},
		{"proxy type", typed("RestProxyError"), social.Unknown, social.CodeResendNeedsConfirmation},
		{"new type", typed("SomethingNewError"), social.Unknown, social.CodeResendNeedsConfirmation},
		{"unexpected code", coded(200, "UNEXPECTED", `["createPost"]`), social.Unknown, social.CodeResendNeedsConfirmation},
		{"no code", coded(200, "", `null`), social.Unknown, social.CodeResendNeedsConfirmation},
		{"error deeper in the answer", coded(200, "NOT_FOUND", `["createPost","post"]`), social.Unknown, social.CodeResendNeedsConfirmation},
		{"error with data", buffertest.Reply{Status: 200, Body: `{"data":{"createPost":{"__typename":"PostActionSuccess"}},"errors":[{"extensions":{"code":"FORBIDDEN"}}]}`},
			social.Unknown, social.CodeResendNeedsConfirmation},
		{"redirect", buffertest.Reply{Status: 307, Header: map[string]string{"Location": "/elsewhere"}}, social.Unknown, social.CodeResendNeedsConfirmation},
		{"other 4xx", buffertest.Reply{Status: 418}, social.Unknown, social.CodeResendNeedsConfirmation},
		{"500", buffertest.Reply{Status: 500}, social.Unknown, social.CodeResendNeedsConfirmation},
		{"502", buffertest.Reply{Status: 502, Body: "<html>"}, social.Unknown, social.CodeResendNeedsConfirmation},
		{"cut off", buffertest.Reply{Drop: true}, social.Unknown, social.CodeResendNeedsConfirmation},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRun(t)
			r.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
				if op == "createPost" {
					return &c.reply, false
				}
				return nil, false
			}
			_, err := r.publish()
			wantErr(t, err, c.kind, c.code)
			if r.s.Count("createPost") != 1 {
				t.Fatalf("requests %v", r.s.Requests())
			}
			if marked := r.state[social.StateCreateSent] != nil; marked != (c.kind == social.Unknown) {
				t.Fatalf("create marker kept: %v", marked)
			}
		})
	}
}

func TestSuccessWithErrorsIsASuccess(t *testing.T) {
	r := newRun(t)
	r.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
		if op != "createPost" {
			return nil, false
		}
		return &buffertest.Reply{Status: 200, Body: `{"data":{"createPost":{"__typename":"PostActionSuccess","post":{"id":"post1"}}},"errors":[{"extensions":{"code":"RATE_LIMIT_EXCEEDED"}}]}`}, true
	}
	got, err := r.publish()
	if err != nil || got.ExternalID != "post1" {
		t.Fatal(got, err)
	}
}

// lost makes the first createPost lose its answer, after storing the post or before.
func (r *run) lost(stored bool) {
	r.s.Override = func(op string, n int) (*buffertest.Reply, bool) {
		if op == "createPost" && n == 1 {
			return &buffertest.Reply{Drop: true}, stored
		}
		return nil, false
	}
}

func TestLostAnswerIsFoundByItsFiles(t *testing.T) {
	r := newRun(t)
	// Older posts of the same channel with the same text, so that ours is on the second page of the list.
	for _, id := range []string{"x1", "x2", "x3"} {
		r.s.Posts = append(r.s.Posts, &buffertest.Post{ID: id, ChannelID: "ch1", Status: "sent", SchedulingType: "automatic", Assets: []string{"other-" + id}, CreatedAt: time.Now()})
	}
	r.lost(true)
	_, err := r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	got, err := r.publish()
	if err != nil || got.ExternalID != "post4" || !got.Searched {
		t.Fatal(got, err, r.s.Requests())
	}
	// A searched post is not kept as ours: the engine has the last word on whether it is.
	if r.s.Count("createPost") != 1 || r.s.Count("upload") != 1 || r.s.Count("posts") != 2 || r.state["post_id"] != nil {
		t.Fatalf("requests %v", r.s.Requests())
	}
}

// Buffer has not promised that two uploads get two ids, so the files alone do not say that a post is ours.
func TestSearchedPostMustAlsoMatchTextAndTime(t *testing.T) {
	cases := map[string]func(p *buffertest.Post){
		"another text":                   func(p *buffertest.Post) { p.Input["text"] = "another caption" },
		"a link Buffer shortened":        func(p *buffertest.Post) { p.Input["text"] = p.Input["text"].(string) + " https://buff.ly/x" },
		"made well before our request":   func(p *buffertest.Post) { p.CreatedAt = p.CreatedAt.Add(-6 * time.Minute) },
		"made well after our request":    func(p *buffertest.Post) { p.CreatedAt = p.CreatedAt.Add(6 * time.Minute) },
		"on another channel of the list": func(p *buffertest.Post) { p.ChannelID = "ch2" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRun(t)
			r.lost(true)
			_, err := r.publish()
			wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
			change(r.s.Posts[0])
			_, err = r.publish()
			wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
			res, err := r.reconcile()
			if err != nil && social.AsError(err).Code != social.CodeResendNeedsConfirmation {
				t.Fatal(err)
			}
			if res.Found || res.Definitive || r.s.Count("createPost") != 1 {
				t.Fatal(res, r.s.Requests())
			}
		})
	}
}

func TestSearchedPostThatFailedIsSentAgainByAPerson(t *testing.T) {
	r := newRun(t)
	r.s.NewStatus = "error"
	r.lost(true)
	_, err := r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	_, err = r.publish()
	wantErr(t, err, social.Permanent, CodePostFailed)
	r.s.NewStatus = "sent"
	if got, err := r.again(); err != nil || got.ExternalID != "post2" || got.Searched || r.s.Count("createPost") != 2 {
		t.Fatal(got, err, r.s.Requests())
	}
}

func TestNotListedForGoodOffersSendAgain(t *testing.T) {
	r := newRun(t)
	r.lost(false)
	_, err := r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	r.state[social.StateCreateSent] = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	res, err := r.reconcile()
	if err != nil || res.Found || res.Definitive || res.Reason != social.CodeResendNeedsConfirmation {
		t.Fatal(res, err)
	}
}

// A post the engine found to belong to another target is never ours again.
func TestPostTakenByAnotherTargetIsLeftAlone(t *testing.T) {
	r := newRun(t)
	r.lost(true)
	_, err := r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	r.state[social.StateTakenPosts] = []any{"post1"}
	_, err = r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	got, err := r.again()
	if err != nil || got.ExternalID != "post2" || r.s.Count("createPost") != 2 {
		t.Fatal(got, err, r.s.Requests())
	}
}

func TestLostAnswerWaitsForAPerson(t *testing.T) {
	r := newRun(t)
	r.lost(false)
	_, err := r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	_, err = r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	if r.s.Count("createPost") != 1 {
		t.Fatalf("sent again by itself: %v", r.s.Requests())
	}
	if _, err := r.again(); err != nil {
		t.Fatal(err)
	}
	if r.s.Count("createPost") != 2 || r.s.Count("upload") != 2 || r.s.Posts[0].Assets[0] != "asset2" {
		t.Fatalf("a second request takes new files: %v", r.s.Requests())
	}
}

func TestTwoCandidatesWaitForAPerson(t *testing.T) {
	r := newRun(t)
	r.lost(true)
	_, err := r.publish()
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	cp := *r.s.Posts[0]
	cp.ID = "post2"
	r.s.Posts = append(r.s.Posts, &cp)
	_, err = r.again() // even a person's "send again" must not add a third
	wantErr(t, err, social.Unknown, social.CodeResendNeedsConfirmation)
	res, err := r.reconcile()
	if err != nil || res.Found || res.Definitive || r.s.Count("createPost") != 1 {
		t.Fatal(res, err, r.s.Requests())
	}
}

func TestStillSendingThenSent(t *testing.T) {
	r := newRun(t)
	r.s.NewStatus = "sending"
	_, err := r.publish()
	wantErr(t, err, social.Unknown, "processing_timeout")
	if r.s.Count("post") != len(waits) {
		t.Fatalf("lookups %d", r.s.Count("post"))
	}
	_, err = r.reconcile()
	wantErr(t, err, social.Unknown, "processing_timeout")
	r.s.Posts[0].Status = "sent"
	res, err := r.reconcile()
	if err != nil || !res.Found || !res.Definitive || res.ExternalID != "post1" || res.URL == "" || res.PublishedAt.IsZero() {
		t.Fatal(res, err)
	}
	if got, err := r.again(); err != nil || got.ExternalID != "post1" || r.s.Count("createPost") != 1 {
		t.Fatal("sent a published post again", got, err)
	}
}

func TestStillSendingThenError(t *testing.T) {
	r := newRun(t)
	r.s.NewStatus = "scheduled"
	_, err := r.publish()
	wantErr(t, err, social.Unknown, "processing_timeout")
	r.s.Posts[0].Status, r.s.Posts[0].Error = "error", "Instagram refused the picture"
	res, err := r.reconcile()
	if err != nil || res.Found || !res.Definitive || res.Listed || res.RepeatSafe {
		t.Fatal(res, err)
	}
	_, err = r.publish()
	wantErr(t, err, social.Permanent, CodePostFailed)
	if !strings.Contains(err.Error(), "Instagram refused the picture") || r.s.Count("createPost") != 1 {
		t.Fatal(err, r.s.Requests())
	}
	r.s.NewStatus = "sent"
	if got, err := r.again(); err != nil || got.ExternalID != "post2" || r.s.Posts[1].Assets[0] == r.s.Posts[0].Assets[0] {
		t.Fatal(got, err)
	}
}

func TestNotPublishedByBuffer(t *testing.T) {
	cases := []struct{ status, notification, code string }{
		{"sent", "notified", CodeReminder},
		{"sent", "markedAsPublished", CodeReminder},
		{"draft", "", CodeApproval},
		{"needs_approval", "", CodeApproval},
	}
	for _, c := range cases {
		t.Run(c.status+" "+c.notification, func(t *testing.T) {
			r := newRun(t)
			r.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
				if op == "post" {
					r.s.Posts[0].NotificationStatus = c.notification
				}
				return nil, false
			}
			r.s.NewStatus = c.status
			_, err := r.publish()
			wantErr(t, err, social.Unknown, c.code)
			res, err := r.reconcile()
			if err != nil || res.Found || res.Definitive || res.Reason != c.code {
				t.Fatal(res, err)
			}
		})
	}
}

func TestSentWithoutALink(t *testing.T) {
	r := newRun(t)
	r.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
		if op == "post" {
			r.s.Posts[0].Link = ""
		}
		return nil, false
	}
	got, err := r.publish()
	if err != nil || got.ExternalID != "post1" || got.URL != "" {
		t.Fatal(got, err)
	}
}

func TestPostRemovedAtBuffer(t *testing.T) {
	r := newRun(t)
	r.s.NewStatus = "sending"
	_, err := r.publish()
	wantErr(t, err, social.Unknown, "processing_timeout")
	r.s.Posts = nil
	_, err = r.publish()
	wantErr(t, err, social.Unknown, CodePostMissing)
	if res, err := r.reconcile(); err != nil || res.Definitive || res.Reason != CodePostMissing {
		t.Fatal(res, err)
	}
	r.s.NewStatus = "sent"
	if _, err := r.again(); err != nil || r.s.Count("createPost") != 2 {
		t.Fatal(err, r.s.Requests())
	}
}

// TestAfterCreateNothingFails: once the post exists, no later answer may let the engine call it failed or send it again.
func TestAfterCreateNothingFails(t *testing.T) {
	for name, reply := range map[string]buffertest.Reply{
		"429": {Status: 429}, "401": {Status: 401}, "403": {Status: 403}, "500": {Status: 500}, "cut off": {Drop: true},
		"not found": buffertest.GraphQLError(200, "NOT_FOUND"), "forbidden": buffertest.GraphQLError(200, "FORBIDDEN"),
		"rubbish": {Status: 200, Body: "<html>"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRun(t)
			r.s.Override = func(op string, _ int) (*buffertest.Reply, bool) {
				if op == "post" {
					return &reply, false
				}
				return nil, false
			}
			_, err := r.publish()
			if social.AsError(err).Kind != social.Unknown {
				t.Fatal(err)
			}
			_, err = r.publish()
			if social.AsError(err).Kind != social.Unknown || r.s.Count("createPost") != 1 {
				t.Fatal(err, r.s.Requests())
			}
		})
	}
}

func TestPostIDThatCannotBeSaved(t *testing.T) {
	r := newRun(t)
	r.fail = func(v map[string]any) error {
		if v["post_id"] != nil {
			return errors.New("database is down")
		}
		return nil
	}
	if got, err := r.publish(); err != nil || got.ExternalID != "post1" || r.s.Count("createPost") != 1 {
		t.Fatal(got, err)
	}
}

func TestSavedFiles(t *testing.T) {
	refused := func(op string, n int) (*buffertest.Reply, bool) {
		if op == "createPost" && n == 1 {
			return &buffertest.Reply{Status: 429}, false
		}
		return nil, false
	}
	for _, gone := range []bool{false, true} {
		r := newRun(t)
		r.s.Override = refused
		_, err := r.publish()
		wantErr(t, err, social.RateLimited, "rate_limited")
		uploads := 1
		if gone { // Buffer deletes a file nothing uses after seven days
			r.s.Uploads, uploads = nil, 1
		}
		if _, err := r.publish(); err != nil {
			t.Fatal(err)
		}
		if r.s.Count("upload") != 1+map[bool]int{true: uploads}[gone] {
			t.Fatalf("gone=%v requests %v", gone, r.s.Requests())
		}
	}
}

func TestProcessingFileIsWaitedFor(t *testing.T) {
	r := newRun(t, video("m1", "mp4"))
	r.s.Processing = true
	if _, err := r.publish(); err != nil {
		t.Fatal(err)
	}
	if r.s.Count("assets") != 2 {
		t.Fatalf("requests %v", r.s.Requests())
	}
}

func TestNoTimeLeft(t *testing.T) {
	r := newRun(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := r.p.Publish(ctx, r.cred, r.request())
	wantErr(t, err, social.Retryable, "deadline_near")
	if r.s.Count("createPost") != 0 || r.state["asset_ids"] == nil || r.state[social.StateCreateSent] != nil {
		t.Fatal(r.s.Requests(), r.state)
	}
}

// TestKeyStaysOutOfErrors: Buffer could echo the key back in a message.
func TestKeyStaysOutOfErrors(t *testing.T) {
	for _, status := range []int{200, 400, 403} {
		for _, op := range []string{"precheck", "upload", "createPost"} {
			r := newRun(t)
			r.s.Override = func(got string, _ int) (*buffertest.Reply, bool) {
				if got != op {
					return nil, false
				}
				return &buffertest.Reply{Status: status, Body: `{"data":{"createPost":{"__typename":"InvalidInputError","message":"bad key ` + r.s.Key + `"}},"errors":[{"message":"bad key ` + r.s.Key + `"}],"message":"bad key ` + r.s.Key + `"}`}, false
			}
			_, err := r.publish()
			if err != nil && strings.Contains(err.Error(), r.s.Key) {
				t.Fatal(op, status, err)
			}
		}
	}
}
