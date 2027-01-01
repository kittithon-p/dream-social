package integrations_test

import (
	"encoding/json"
	"testing"

	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

func TestArticleListCanBeReadToItsEnd(t *testing.T) {
	f := setup(t, nil)
	f.exec(`INSERT INTO articles (workspace_id, brand_id, url, title, status, content_hash)
		SELECT $1, $2, 'https://example.com/' || g, 'title ' || g, 'published', '\x00' FROM generate_series(1, 51) g`, f.o.WS, f.o.BrandA)
	type page struct {
		Data       []integrations.ArticleDTO `json:"data"`
		NextCursor *string                   `json:"next_cursor"`
	}
	get := func(query string) (p page) {
		r := f.o.C.Do("GET", apitest.WS(f.o.WS, "/articles")+query, nil).Expect(200)
		if err := json.Unmarshal(r.Body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := get("")
	if len(first.Data) != 50 || first.NextCursor == nil {
		t.Fatalf("first page: %d rows, next_cursor %v, want 50 and a cursor", len(first.Data), first.NextCursor)
	}
	second := get("?cursor=" + *first.NextCursor)
	if len(second.Data) != 1 || second.NextCursor != nil || second.Data[0].ID == first.Data[49].ID {
		t.Fatalf("second page: %+v, next_cursor %v, want the one row left", second.Data, second.NextCursor)
	}
}
