package posts_test

import (
	"net/url"
	"testing"

	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// The search box matches what was typed: %, _ and \ are ordinary characters, not parts of the pattern.
func TestPostSearchTakesTheQueryLiterally(t *testing.T) {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", nil)
	for _, title := range []string{`a\b`, "ab", "100%", "1000"} {
		pe.create(o.C, o.WS, map[string]any{"brand_id": o.BrandA, "title": title, "caption": "x"})
	}
	for q, want := range map[string]string{`a\b`: `a\b`, "0%": "100%"} {
		list := apitest.Data[[]posts.PostListItem](o.C.Do("GET", apitest.WS(o.WS, "/posts?q="+url.QueryEscape(q)), nil).Expect(200))
		if len(list) != 1 || list[0].Title != want {
			t.Errorf("search %q = %+v", q, list)
		}
	}
}
