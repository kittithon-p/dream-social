package publishing

import (
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/googlebusiness"
	pt "github.com/kittithon-p/dream-social/internal/social/providertest"
)

// A Business Profile post is labelled with a language. Without a choice for the destination it is the brand's content
// language, and no label at all when the brand has none: never a language somebody else speaks.
func TestGoogleBusinessPostsInTheLanguageOfTheBrand(t *testing.T) {
	for name, c := range map[string]struct{ brand, options, want string }{
		"language of the brand":     {brand: "en", want: "en"},
		"choice of the destination": {brand: "en", options: `{"language_code":"de"}`, want: "de"},
		"brand without a language":  {brand: ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := pt.New(t)
			cfg := googlebusiness.Config{ClientID: "cid", ClientSecret: "s", BaseURL: s.URL, PollInterval: time.Millisecond, PollTimeout: time.Second}
			e := newEnv(t, Options{RealPublishingEnabled: true}, googlebusiness.New(cfg, s.Client))
			e.f.Exec(t, "UPDATE brands SET default_language = $1 WHERE id = $2", c.brand, e.brand.ID)
			a := e.account(social.GoogleBusiness, "live")
			if err := (KeyringCredentials{Keys: e.keys}).SaveCredential(e.ctx, e.q, e.f.WorkspaceID, a.ID, "oauth2", social.Credential{AccessToken: "tok-123456"}); err != nil {
				t.Fatal(err)
			}
			create := "/v4/" + a.ExternalAccountID + "/localPosts"
			live := map[string]any{"name": "post-1", "state": "LIVE"}
			s.On("POST", create, pt.Reply(200, live))
			s.On("GET", "/v4/post-1", pt.Reply(200, live))
			spec := e.spec(a)
			spec.Caption = "open house"
			if c.options != "" {
				spec.TargetOptions = []string{c.options}
			}
			post := e.f.Post(t, spec)
			e.publishNow(post)
			e.process(post.Targets[0].ID)
			e.expectTarget(post.Targets[0].ID, StatusPublished)
			if got, ok := s.Last("POST", create).JSON(t)["languageCode"]; (c.want == "" && ok) || (c.want != "" && got != c.want) {
				t.Errorf("languageCode = %v, want %q", got, c.want)
			}
		})
	}
}
