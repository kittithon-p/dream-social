package bluesky

import (
	"context"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

// The first comment is removed with the request the platform documents for it.
func TestDeleteFirstComment(t *testing.T) {
	s, p := setup(t)
	s.On("POST", "/xrpc/com.atproto.repo.deleteRecord", pt.Reply(200, map[string]any{}))
	if err := p.DeleteComment(context.Background(), social.Credential{AccessToken: "tok"}, social.Account{ExternalAccountID: did}, "p1", "at://"+did+"/app.bsky.feed.post/c1"); err != nil {
		t.Fatal(err)
	}
	if s.Count("POST", "/xrpc/com.atproto.repo.deleteRecord") != 1 {
		t.Fatal(s.All())
	}
}
