package social

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestCredentialNeverPrintsSecrets(t *testing.T) {
	c := Credential{AccessToken: "EAAB-secret", RefreshToken: "r-secret"}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%v %+v %#v", c, c, c)} {
		if contains(s, "secret") {
			t.Fatalf("secret leaked: %s", s)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestClassifyHTTP(t *testing.T) {
	h := http.Header{"Retry-After": {"120"}}
	cases := map[int]ErrorKind{429: RateLimited, 401: AuthExpired, 504: Unknown, 408: Unknown, 503: Retryable, 400: Permanent, 403: Permanent}
	for status, want := range cases {
		if got := ClassifyHTTP(status, h, "", "").Kind; got != want {
			t.Errorf("%d: %s want %s", status, got, want)
		}
	}
	if e := ClassifyHTTP(429, h, "", ""); e.RetryAfter != 2*time.Minute || e.Code != "http_429" {
		t.Fatalf("%+v", e)
	}
}

func TestAsErrorDefaultsToUnknown(t *testing.T) {
	if AsError(errors.New("boom")).Kind != Unknown {
		t.Fatal("untyped errors must be treated as unknown (reconcile before retry)")
	}
	if AsError(fmt.Errorf("wrap: %w", context.DeadlineExceeded)).Code != "timeout" {
		t.Fatal("deadline must map to timeout")
	}
	if AsError(fmt.Errorf("wrap: %w", &Error{Kind: Permanent})).Kind != Permanent {
		t.Fatal("wrapped typed errors must be preserved")
	}
}

type fakeProvider struct{ key string }

func (f fakeProvider) Key() string { return f.key }
func (fakeProvider) Publish(context.Context, Credential, PublishRequest) (PublishResult, error) {
	return PublishResult{}, nil
}
func (fakeProvider) Reconcile(context.Context, Credential, PublishRequest) (ReconcileResult, error) {
	return ReconcileResult{}, nil
}
func (fakeProvider) ValidateAccount(context.Context, Credential, Account) (AccountInfo, error) {
	return AccountInfo{}, nil
}

func TestRegistryRejectsMockWhenNotAllowed(t *testing.T) {
	if _, err := NewRegistry(false, fakeProvider{Mock}); err == nil {
		t.Fatal("mock must be rejected in production registries")
	}
	r, err := NewRegistry(true, fakeProvider{Mock}, fakeProvider{Facebook})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Get(Facebook); !ok {
		t.Fatal("facebook missing")
	}
	if _, err := NewRegistry(true, fakeProvider{X}, fakeProvider{X}); err == nil {
		t.Fatal("duplicate registration must fail")
	}
}

func TestFormatCapability(t *testing.T) {
	cases := []struct {
		format string
		kinds  []string
		want   string
	}{
		{FormatFeed, nil, "text"}, {FormatFeed, []string{"image"}, "image"}, {FormatFeed, []string{"image", "image"}, "carousel"},
		{FormatFeed, []string{"video"}, "video"}, {FormatReel, []string{"video"}, "reels_short"}, {FormatStory, []string{"image"}, "stories"},
	}
	for _, c := range cases {
		if got := FormatCapability(c.format, c.kinds); got != c.want {
			t.Errorf("%s %v = %s want %s", c.format, c.kinds, got, c.want)
		}
	}
	if CapabilityKey(YouTube, FormatShort) != "youtube_shorts" || CapabilityKey(Facebook, FormatReel) != Facebook {
		t.Fatal("capability key mapping")
	}
}
