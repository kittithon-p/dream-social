package youtube

import (
	"context"
	"testing"

	"github.com/kittithon-p/dream-social/internal/social"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

// The first comment is removed with the request the platform documents for it.
func TestDeleteFirstComment(t *testing.T) {
	s, p := setup(t)
	s.On("DELETE", "/youtube/v3/comments", pt.Reply(200, map[string]any{}))
	if err := p.DeleteComment(context.Background(), social.Credential{AccessToken: "tok"}, social.Account{}, "p1", "c1"); err != nil {
		t.Fatal(err)
	}
	if s.Count("DELETE", "/youtube/v3/comments") != 1 {
		t.Fatal(s.All())
	}
}
