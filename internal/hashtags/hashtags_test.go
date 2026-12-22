package hashtags_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/hashtags"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

func TestHashtagSets(t *testing.T) {
	e := apitest.New(t, func(e *apitest.Env, m apitest.Mounts) { (&hashtags.API{Pool: e.Pool}).Routes(m.WS) })
	o := e.NewOwner("owner@example.com", nil)
	base := apitest.WS(o.WS, "/brands/"+o.BrandA.String()+"/hashtag-sets")

	set := apitest.Data[hashtags.Set](o.C.Do("POST", base, map[string]any{"name": " Launch ", "tags": []string{"#Sale", "sale", "#new menu"}}).Expect(201))
	if set.Name != "Launch" || len(set.Tags) != 2 || set.Tags[0] != "Sale" || set.Tags[1] != "newmenu" {
		t.Fatalf("%+v", set)
	}
	o.C.Do("POST", base, map[string]any{"name": "launch", "tags": []string{"a"}}).ExpectErr(422, "validation_failed")
	o.C.Do("POST", base, map[string]any{"name": "x", "tags": []string{"#"}}).ExpectErr(422, "validation_failed")
	o.C.Do("PATCH", base+"/"+set.ID.String(), map[string]any{"name": "Launch", "tags": []string{"b"}}).Expect(200)
	if got := apitest.Data[[]hashtags.Set](o.C.Do("GET", base, nil).Expect(200)); len(got) != 1 || got[0].Tags[0] != "b" {
		t.Fatalf("%+v", got)
	}
	// Another brand does not see or touch it, and an editor only reads.
	other := apitest.WS(o.WS, "/brands/"+o.BrandB.String()+"/hashtag-sets")
	o.C.Do("DELETE", other+"/"+set.ID.String(), nil).Expect(404)
	editor := e.User("editor@example.com", "Editor")
	e.Member(o.WS, editor, "editor", []uuid.UUID{o.BrandA})
	c := e.As(editor)
	c.Do("GET", base, nil).Expect(200)
	c.Do("GET", other, nil).Expect(404)
	c.Do("POST", base, map[string]any{"name": "y", "tags": []string{"a"}}).Expect(403)
	o.C.Do("DELETE", base+"/"+set.ID.String(), nil).Expect(204)
}
