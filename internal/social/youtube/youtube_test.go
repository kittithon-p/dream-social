package youtube

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

const (
	token   = "YT-ACCESS-TOKEN-123"
	secret  = "YT-CLIENT-SECRET-1"
	initURL = "/upload/youtube/v3/videos"
)

func newProvider(s *pt.Server) *Provider {
	return New(Config{ClientID: "cid", ClientSecret: secret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func location(s *pt.Server) pt.Handler {
	return func(w http.ResponseWriter, _ pt.Request, _ int) {
		w.Header().Set("Location", s.URL+"/session?upload_id=SESSIONSECRET")
		pt.JSON(w, 200, map[string]any{})
	}
}

func processed() pt.Handler {
	return pt.Reply(200, map[string]any{"items": []any{map[string]any{"status": map[string]any{"uploadStatus": "processed"}}}})
}

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	s.On("POST", initURL, location(s))
	s.On("GET", "/youtube/v3/videos", processed())
	return s, newProvider(s)
}

func video(cp *pt.Checkpoints) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: "UC1"}, Format: social.FormatShort, Caption: "ติว TCAS\nรายละเอียด",
		Media: []social.Media{pt.Video("https://cdn.example/v.mp4", nil)}}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func TestUploadPrivateByDefaultWithComment(t *testing.T) {
	s, p := setup(t)
	s.On("PUT", "/session", pt.Reply(201, map[string]any{"id": "vid1"}))
	s.On("POST", "/youtube/v3/commentThreads", pt.Reply(200, map[string]any{"id": "cm1"}))
	cp := &pt.Checkpoints{}
	r := video(cp)
	r.FirstComment = "#dek70"
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "vid1")
	pt.Equal(t, "url", res.URL, "https://www.youtube.com/watch?v=vid1")
	pt.Equal(t, "comment", res.FirstCommentID, "cm1")
	in := s.Last("POST", initURL)
	body := in.JSON(t)
	pt.Equal(t, "privacy", body["status"].(map[string]any)["privacyStatus"].(string), "private")
	pt.Equal(t, "title", body["snippet"].(map[string]any)["title"].(string), "ติว TCAS")
	pt.Equal(t, "length", in.Header.Get("X-Upload-Content-Length"), "24")
	pt.Equal(t, "range", s.Last("PUT", "/session").Header.Get("Content-Range"), "bytes 0-23/24")

	r.Options = map[string]any{"scheduled_publish_time": "2027-01-02T03:00:00Z", "privacy_level": "public"}
	r.PriorState, r.FirstComment = nil, ""
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	st := s.Last("POST", initURL).JSON(t)["status"].(map[string]any)
	pt.Equal(t, "scheduled is private", st["privacyStatus"].(string), "private")
	pt.Equal(t, "publishAt", st["publishAt"].(string), "2027-01-02T03:00:00Z")
}

func TestLostAnswerIsResolvedByTheSession(t *testing.T) {
	s, p := setup(t)
	s.On("PUT", "/session", pt.Seq(pt.Reply(503, map[string]any{}), pt.Reply(200, map[string]any{"id": "vid1"})))
	cp := &pt.Checkpoints{}
	r := video(cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	pt.NoSecret(t, err, "SESSIONSECRET", token)
	r.PriorState = cp.Last()
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "vid1" {
		t.Fatalf("reconcile: %+v %v", res, err)
	}
	pt.Equal(t, "status query", s.Last("PUT", "/session").Header.Get("Content-Range"), "bytes */24")
	r.PriorState = cp.Last()
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "one session", s.Count("POST", initURL), 1)
}

// An upload YouTube turned down is not a published video: the answer sends the engine back to Publish, which fails with
// YouTube's reason and uploads nothing again.
func TestReconcileDoesNotReportARejectedUploadAsPublished(t *testing.T) {
	for name, prior := range map[string]func(s *pt.Server) map[string]any{
		"video id saved": func(*pt.Server) map[string]any { return map[string]any{"video_id": "vid1"} },
		"id from the upload session": func(s *pt.Server) map[string]any {
			s.On("PUT", "/session", pt.Reply(200, map[string]any{"id": "vid1"}))
			return map[string]any{"session_uri": s.URL + "/session"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, p := setup(t)
			s.On("GET", "/youtube/v3/videos", pt.Reply(200, map[string]any{"items": []any{map[string]any{"status": map[string]any{"uploadStatus": "rejected", "rejectionReason": "copyright"}}}}))
			r := video(nil)
			r.PriorState = prior(s)
			res, err := p.Reconcile(context.Background(), cred(), r)
			if err != nil || res.Found || !res.Definitive {
				t.Fatalf("reconcile: %+v %v", res, err)
			}
		})
	}
}

// Only "processed" shows that the video is there. While YouTube still works on it, or when the list does not hold it,
// the check cannot tell, and the engine asks again later: a rejection can still come.
func TestReconcileWaitsForAVideoThatIsNotProcessed(t *testing.T) {
	for name, items := range map[string][]any{
		"still processing":        {map[string]any{"status": map[string]any{"uploadStatus": "uploaded"}}},
		"missing from the answer": {},
	} {
		t.Run(name, func(t *testing.T) {
			s, p := setup(t)
			s.On("GET", "/youtube/v3/videos", pt.Reply(200, map[string]any{"items": items}))
			r := video(nil)
			r.PriorState = map[string]any{"video_id": "vid1"}
			res, err := p.Reconcile(context.Background(), cred(), r)
			if err == nil || social.AsError(err).Kind != social.Unknown {
				t.Fatalf("reconcile: %+v %v", res, err)
			}
		})
	}
}

func TestResumeFromReceivedRange(t *testing.T) {
	s, p := setup(t)
	s.On("PUT", "/session", pt.Seq(func(w http.ResponseWriter, _ pt.Request, _ int) {
		w.Header().Set("Range", "bytes=0-9")
		w.WriteHeader(http.StatusPermanentRedirect)
	}, pt.Reply(201, map[string]any{"id": "vid1"})))
	r := video(nil)
	r.PriorState = map[string]any{"session_uri": s.URL + "/session"}
	if _, err := p.Publish(context.Background(), cred(), r); err != nil {
		t.Fatal(err)
	}
	up := s.Last("PUT", "/session")
	pt.Equal(t, "range", up.Header.Get("Content-Range"), "bytes 10-23/24")
	pt.Equal(t, "rest of file", len(up.Body), 14)
	pt.Equal(t, "no new session", s.Count("POST", initURL), 0)
}

func TestExpiredSessionAndRejection(t *testing.T) {
	s, p := setup(t)
	s.On("PUT", "/session", pt.Reply(404, map[string]any{}))
	cp := &pt.Checkpoints{}
	r := video(cp)
	r.PriorState = map[string]any{"session_uri": s.URL + "/session"}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	r.PriorState["create_sent_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Definitive {
		t.Fatalf("expired after all bytes were sent: %+v %v", res, err)
	}

	s.On("GET", "/youtube/v3/videos", pt.Reply(200, map[string]any{"items": []any{map[string]any{"status": map[string]any{"uploadStatus": "rejected", "rejectionReason": "duplicate"}}}}))
	r.PriorState = map[string]any{"video_id": "vid1"}
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Permanent)

	r = video(nil)
	r.Format, r.Media = social.FormatText, nil
	_, err = p.Publish(context.Background(), cred(), r)
	pt.NotSupported(t, err)
}

func TestErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", initURL, nil, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), video(nil))
		return err
	}, token, secret)

	s, p := setup(t)
	s.On("POST", initURL, pt.Reply(403, map[string]any{"error": map[string]any{"message": "quota", "errors": []any{map[string]any{"reason": "quotaExceeded"}}}}))
	_, err := p.Publish(context.Background(), cred(), video(nil))
	pt.Kind(t, err, social.RateLimited)
}

func TestOAuthRefreshValidateDelete(t *testing.T) {
	s, p := setup(t)
	u := p.AuthorizeURL("st", "ver", "https://app.example/cb")
	if !strings.Contains(u, "access_type=offline") || !strings.Contains(u, "youtube.upload") {
		t.Fatal(u)
	}
	s.On("POST", "/token", pt.Seq(pt.Reply(200, map[string]any{"access_token": "a1", "refresh_token": "r1", "expires_in": 3600}),
		pt.Reply(200, map[string]any{"access_token": "a2", "expires_in": 3600}), pt.Reply(400, map[string]any{"error": "invalid_grant"})))
	s.On("GET", "/youtube/v3/channels", pt.Reply(200, map[string]any{"items": []any{map[string]any{"id": "UC1", "snippet": map[string]any{"title": "Green4Living"}}}}))
	s.On("DELETE", "/youtube/v3/videos", pt.Reply(204, nil))
	c, accts, err := p.Exchange(context.Background(), "code", "ver", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "channel", accts[0].ExternalAccountID, "UC1")
	next, err := p.Refresh(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "access", next.AccessToken, "a2")
	pt.Equal(t, "refresh token kept", next.RefreshToken, "r1")
	_, err = p.Refresh(context.Background(), next)
	pt.Kind(t, err, social.AuthExpired)
	if _, err := p.ValidateAccount(context.Background(), cred(), social.Account{ExternalAccountID: "UC1"}); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(context.Background(), cred(), social.Account{}, "vid1"); err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "deleted id", s.Last("DELETE", "/youtube/v3/videos").Query.Get("id"), "vid1")
}

func TestHumanResendOnlyAfterTheSessionIsGone(t *testing.T) {
	s, p := setup(t)
	s.On("PUT", "/session", pt.Seq(pt.Reply(200, map[string]any{"id": "vid1"}), pt.Reply(404, map[string]any{})))
	mark := time.Now().UTC().Format(time.RFC3339Nano)
	r := video(nil)
	r.PriorState = map[string]any{"session_uri": s.URL + "/session", social.StateCreateSent: mark, social.StateResendFor: mark}
	// A live session still answers: the finished video is used, nothing is uploaded again.
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil || res.ExternalID != "vid1" {
		t.Fatalf("live session: %+v %v", res, err)
	}
	cp := &pt.Checkpoints{}
	r.Checkpoint = cp.Func()
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	for _, k := range []string{"session_uri", social.StateCreateSent, social.StateResendFor} {
		if _, ok := cp.Last()[k]; ok {
			t.Fatalf("%s kept", k)
		}
	}
	pt.Equal(t, "no new session yet", s.Count("POST", initURL), 0)
}

// The permission is used by the chunk it let through; a session that disappears afterwards needs a new one.
func TestPermissionToResendIsUsedByTheLastChunk(t *testing.T) {
	s, p := setup(t)
	s.On("PUT", "/session", pt.Seq(
		pt.Reply(http.StatusPermanentRedirect, map[string]any{}), // status query: nothing received
		pt.Reply(500, map[string]any{}),                          // the last chunk's answer is lost
		pt.Reply(404, map[string]any{}),                          // the session is gone
	))
	mark := time.Now().UTC().Format(time.RFC3339Nano)
	cp := &pt.Checkpoints{}
	r := video(cp)
	r.PriorState = map[string]any{"session_uri": s.URL + "/session", social.StateCreateSent: mark, social.StateResendFor: mark}
	if _, err := p.Publish(context.Background(), cred(), r); err == nil {
		t.Fatal("the lost answer must be an error")
	}
	r.PriorState = cp.Last()
	_, err := p.Publish(context.Background(), cred(), r)
	if social.AsError(err).Code != social.CodeResendNeedsConfirmation {
		t.Fatalf("error = %v", err)
	}
	pt.Equal(t, "no new session", s.Count("POST", initURL), 0)
}
