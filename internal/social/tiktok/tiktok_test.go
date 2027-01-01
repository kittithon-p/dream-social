package tiktok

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
	token  = "TT-ACCESS-TOKEN-123"
	secret = "TT-CLIENT-SECRET-1"

	creatorPath = "/v2/post/publish/creator_info/query/"
	initPath    = "/v2/post/publish/video/init/"
	statusPath  = "/v2/post/publish/status/fetch/"
)

func newProvider(s *pt.Server) *Provider {
	return New(Config{ClientID: "ck", ClientSecret: secret, BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}, s.Client)
}

func ok(data map[string]any) pt.Handler {
	return pt.Reply(200, map[string]any{"data": data, "error": map[string]any{"code": "ok"}})
}

func creatorOK() pt.Handler {
	return ok(map[string]any{"privacy_level_options": []any{"PUBLIC_TO_EVERYONE", "SELF_ONLY"}, "max_video_post_duration_sec": 180})
}

func states(v ...string) pt.Handler {
	hs := make([]pt.Handler, 0, len(v))
	for _, s := range v {
		hs = append(hs, ok(map[string]any{"status": s}))
	}
	return pt.Seq(hs...)
}

func setup(t *testing.T) (*pt.Server, *Provider) {
	s := pt.New(t)
	s.On("POST", creatorPath, creatorOK())
	s.On("POST", initPath, ok(map[string]any{"publish_id": "pub1", "upload_url": s.URL + "/upload?sig=UPLOADSECRET"}))
	return s, newProvider(s)
}

func video(cp *pt.Checkpoints) social.PublishRequest {
	r := social.PublishRequest{Account: social.Account{ExternalAccountID: "open1"}, Format: social.FormatShort, Caption: "รีวิว #tcas",
		Media: []social.Media{pt.Video("https://cdn.example/v.mp4", nil)}}
	if cp != nil {
		r.Checkpoint = cp.Func()
	}
	return r
}

func cred() social.Credential { return social.Credential{AccessToken: token} }

func TestUnauditedVideoIsPrivateAndResumable(t *testing.T) {
	s, p := setup(t)
	s.On("PUT", "/upload", pt.Seq(pt.Reply(500, map[string]any{}), pt.Reply(201, map[string]any{})))
	s.On("POST", statusPath, states("PROCESSING_UPLOAD", "PROCESSING_UPLOAD", "PUBLISH_COMPLETE"))
	cp := &pt.Checkpoints{}
	r := video(cp)
	r.Options = map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE"}
	r.FirstComment = "x"
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Retryable)
	pt.NoSecret(t, err, "UPLOADSECRET")
	r.PriorState = cp.Last()
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "pub1")
	pt.Equal(t, "one init", s.Count("POST", initPath), 1)
	info := s.Last("POST", initPath).JSON(t)["post_info"].(map[string]any)
	pt.Equal(t, "privacy forced", info["privacy_level"].(string), "SELF_ONLY")
	pt.Equal(t, "comments off by default", info["disable_comment"].(bool), true)
	up := s.Last("PUT", "/upload")
	pt.Equal(t, "range", up.Header.Get("Content-Range"), "bytes 0-23/24")
	pt.Equal(t, "no bearer on upload", up.Header.Get("Authorization"), "")
	if w, _ := cp.Last()[StateWarning].(string); !strings.Contains(w, "SELF_ONLY") {
		t.Fatalf("no warning: %v", cp.Last())
	}
	if res.FirstCommentErr == nil || res.FirstCommentErr.Code != "not_supported" {
		t.Fatal("first comment must be reported as unsupported")
	}
}

func TestAuditedNeedsAnExplicitPrivacyAndUsesPublicID(t *testing.T) {
	s, p := setup(t)
	r := video(nil)
	r.Account.Flags = map[string]bool{FlagAudited: true}
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Equal(t, "code", pt.KindError(t, err, social.Permanent).Code, "privacy_level_required")
	pt.Equal(t, "no init", s.Count("POST", initPath), 0)

	s.On("PUT", "/upload", pt.Reply(201, map[string]any{}))
	s.On("POST", statusPath, pt.Seq(states("PROCESSING_UPLOAD"),
		ok(map[string]any{"status": "PUBLISH_COMPLETE", "publicaly_available_post_id": []any{7412345678901234567}}))) //nolint:misspell // TikTok field name
	r.Options = map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE", "allow_comment": true}
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "public id", res.ExternalID, "7412345678901234567")
}

func TestPhotoPost(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/v2/post/publish/content/init/", ok(map[string]any{"publish_id": "ph1"}))
	s.On("POST", statusPath, states("PROCESSING_DOWNLOAD", "PUBLISH_COMPLETE"))
	r := video(nil)
	r.Format, r.Media = social.FormatCarousel, []social.Media{pt.Image("https://cdn.example/1.jpg"), pt.Image("https://cdn.example/2.jpg")}
	res, err := p.Publish(context.Background(), cred(), r)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "id", res.ExternalID, "ph1")
	body := s.Last("POST", "/v2/post/publish/content/init/").JSON(t)
	pt.Equal(t, "type", body["media_type"].(string), "PHOTO")
	pt.Equal(t, "source", body["source_info"].(map[string]any)["source"].(string), "PULL_FROM_URL")
}

func TestLostInitIsNeverRepeated(t *testing.T) {
	s, p := setup(t)
	s.On("POST", initPath, pt.Reply(http.StatusBadGateway, map[string]any{}))
	cp := &pt.Checkpoints{}
	r := video(cp)
	_, err := p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	r.PriorState = cp.Last()
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || res.Definitive {
		t.Fatalf("must be inconclusive: %+v %v", res, err)
	}
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	pt.Equal(t, "one init", s.Count("POST", initPath), 1)

	// A person chose to send again: exactly one new init; if that one is lost too, automatic retries refuse again.
	r.PriorState[social.StateResendFor] = r.PriorState[social.StateCreateSent]
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	pt.Equal(t, "second init", s.Count("POST", initPath), 2)
	r.PriorState = cp.Last()
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Unknown)
	pt.Equal(t, "no third init", s.Count("POST", initPath), 2)
}

func TestReconcileByStatusAndFailures(t *testing.T) {
	s, p := setup(t)
	s.On("POST", statusPath, states("PUBLISH_COMPLETE", "PROCESSING_UPLOAD"))
	r := video(nil)
	r.PriorState = map[string]any{"publish_id": "pub1"}
	res, err := p.Reconcile(context.Background(), cred(), r)
	if err != nil || !res.Found || res.ExternalID != "pub1" {
		t.Fatalf("complete: %+v %v", res, err)
	}
	r.PriorState = map[string]any{"publish_id": "pub1", "upload_url": "https://upload.example/v", "uploaded_chunks": 0}
	res, err = p.Reconcile(context.Background(), cred(), r)
	if err != nil || res.Found || !res.Definitive {
		t.Fatalf("unfinished: %+v %v", res, err)
	}

	s.On("POST", statusPath, ok(map[string]any{"status": "FAILED", "fail_reason": "file_format_check_failed"}))
	cp := &pt.Checkpoints{}
	r.Checkpoint = cp.Func()
	_, err = p.Publish(context.Background(), cred(), r)
	pt.Kind(t, err, social.Permanent)
	if _, kept := cp.Last()["publish_id"]; kept {
		t.Fatal("failed publish_id kept")
	}
}

// A video that is fully with TikTok may still go online, so only FAILED or a half uploaded file is "not published".
func TestAVideoStillProcessingIsNotReportedAsUnpublished(t *testing.T) {
	uploaded := map[string]any{"publish_id": "pub1", "upload_url": "https://upload.example/v", "uploaded_chunks": 1}
	for name, c := range map[string]struct {
		status string
		state  map[string]any
		want   string
	}{
		"processing an uploaded video": {"PROCESSING_UPLOAD", uploaded, "processing_timeout"},
		"fetching photos":              {"PROCESSING_DOWNLOAD", map[string]any{"publish_id": "pub1", "uploaded_chunks": 0}, "processing_timeout"},
		"upload not finished":          {"PROCESSING_UPLOAD", map[string]any{"publish_id": "pub1", "upload_url": "https://upload.example/v", "uploaded_chunks": 0}, "not published"},
		"failed":                       {"FAILED", uploaded, "not published"},
	} {
		t.Run(name, func(t *testing.T) {
			s, p := setup(t)
			s.On("POST", statusPath, states(c.status))
			r := video(nil)
			r.PriorState = c.state
			res, err := p.Reconcile(context.Background(), cred(), r)
			got := "not published"
			switch {
			case err != nil:
				got = social.AsError(err).Code
			case res.Found:
				got = "found"
			case !res.Definitive:
				got = "inconclusive"
			}
			pt.Equal(t, "answer", got, c.want)
		})
	}
}

func TestErrorMapping(t *testing.T) {
	pt.ErrorMapping(t, "POST", creatorPath, nil, func(s *pt.Server) error {
		_, err := newProvider(s).Publish(context.Background(), cred(), video(nil))
		return err
	}, token, secret)

	for code, kind := range map[string]social.ErrorKind{"access_token_invalid": social.AuthExpired, "spam_risk_too_many_posts": social.RateLimited,
		"privacy_level_option_mismatch": social.Permanent, "internal_error": social.Retryable} {
		s, p := setup(t)
		s.On("POST", creatorPath, pt.Reply(200, map[string]any{"error": map[string]any{"code": code, "message": "m " + token}}))
		_, err := p.Publish(context.Background(), cred(), video(nil))
		pt.Kind(t, err, kind)
		pt.NoSecret(t, err, token)
	}
}

func TestOAuthAndRotatingRefresh(t *testing.T) {
	s, p := setup(t)
	if u := p.AuthorizeURL("st", "", "https://app.example/cb"); !strings.Contains(u, "client_key=ck") || !strings.Contains(u, "video.publish") {
		t.Fatal(u)
	}
	s.On("POST", "/v2/oauth/token/", pt.Seq(
		pt.Reply(200, map[string]any{"access_token": "a1", "refresh_token": "r1", "expires_in": 7200, "refresh_expires_in": 15552000}),
		pt.Reply(200, map[string]any{"access_token": "a2", "refresh_token": "r2", "expires_in": 7200}),
		pt.Reply(200, map[string]any{"error": "invalid_grant", "error_description": "expired"})))
	s.On("GET", "/v2/user/info/", ok(map[string]any{"user": map[string]any{"open_id": "open1", "display_name": "Green4Living"}}))
	c, accts, err := p.Exchange(context.Background(), "code", "", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "account", accts[0].ExternalAccountID, "open1")
	next, err := p.Refresh(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	pt.Equal(t, "sent old", s.Last("POST", "/v2/oauth/token/").Form.Get("refresh_token"), "r1")
	pt.Equal(t, "new refresh", next.RefreshToken, "r2")
	if next.RefreshExpiresAt == nil {
		t.Fatal("refresh expiry lost")
	}
	_, err = p.Refresh(context.Background(), next)
	pt.Kind(t, err, social.AuthExpired)
}
