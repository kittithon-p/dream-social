package integrations_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/integrations"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
	"github.com/kittithon-p/dream-social/internal/rbac"
)

// An import by an AI client starts no automation rule, but still pulls back the unsent posts of a changed article.
func TestImportByAIClientHoldsTheAnnouncement(t *testing.T) {
	f := setup(t, map[string]any{"mode": "automatic"})
	body := "first version"
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><head><meta property="og:title" content="Page"></head><body><p>` + body + `</p></body></html>`))
	}))
	t.Cleanup(page.Close)

	importAsMCP := func(confirmed ...string) int {
		t.Helper()
		r := chi.NewRouter()
		r.Route("/workspaces/{workspaceID}", f.svc.Routes)
		ctx := identity.WithPrincipal(t.Context(), &identity.Principal{Kind: identity.KindMCP, UserID: f.o.UserID, MCPClientID: "c", IsAIAgent: true})
		ctx = identity.WithAccess(ctx, rbac.NewAccess(f.o.WS, "owner", "Owner", []string{rbac.PermPostsDraft}, true, nil))
		if len(confirmed) > 0 {
			ctx = integrations.WithConfirmedImport(ctx, confirmed[0])
		}
		req, _ := json.Marshal(map[string]any{"brand_id": f.o.BrandA, "url": page.URL + "/a"})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodPost, "/workspaces/"+f.o.WS.String()+"/articles/import", bytes.NewReader(req)))
		return rec.Code
	}
	byPerson := func() {
		t.Helper()
		f.o.C.Do("POST", apitest.WS(f.o.WS, "/articles/import"), map[string]any{"brand_id": f.o.BrandA, "url": page.URL + "/a"}).Expect(201)
		f.drain()
	}
	preview := func() integrations.ImportPreview {
		t.Helper()
		p, err := f.svc.PreviewImport(t.Context(), f.o.WS, f.o.BrandA, page.URL+"/a")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	if code := importAsMCP(); code != http.StatusCreated { // a new article
		t.Fatal(code)
	}
	f.drain()
	if len(f.events) != 0 {
		t.Fatalf("a new article imported by an AI client reached the rules: %+v", f.events)
	}
	// A person importing the unchanged page announces the publication, exactly once.
	byPerson()
	byPerson()
	if len(f.events) != 1 || f.events[0].Event != integrations.EventPublished {
		t.Fatalf("events = %+v", f.events)
	}

	post := f.scheduledPost(f.account("Mock"))
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")
	body = "second version"
	// The change would unschedule the post: refused without a confirmation of exactly this content.
	if code := importAsMCP(); code != http.StatusConflict {
		t.Fatal(code)
	}
	if code := importAsMCP("stale"); code != http.StatusConflict {
		t.Fatal(code)
	}
	f.drain()
	f.expect(post, "SCHEDULED", "SCHEDULED", "1")
	seen := preview()
	if !seen.Changed || len(seen.AffectedPosts) != 1 {
		t.Fatalf("preview = %+v", seen)
	}
	if code := importAsMCP(seen.ContentHash); code != http.StatusCreated {
		t.Fatal(code)
	}
	f.drain()
	f.expect(post, "PENDING_REVIEW", "PENDING_REVIEW", "0")
	if len(f.events) != 1 {
		t.Fatalf("events = %+v", f.events)
	}
	// The held change reaches the rules with the next trusted import, even an unchanged one.
	byPerson()
	if len(f.events) != 2 || f.events[1].Event != integrations.EventUpdated {
		t.Fatalf("events = %+v", f.events)
	}
}

// The publication an AI import held back is also announced by the content source itself.
func TestIntegrationAnnouncesWhatAIImported(t *testing.T) {
	f := setup(t, nil)
	src := f.generic()
	const url = "https://blog.example.com/a"
	f.exec(`INSERT INTO articles (workspace_id, brand_id, url, title, status, content_hash, unannounced_event)
		VALUES ($1, $2, $3, 'Title', 'published', 'x', 'published')`, f.o.WS, f.o.BrandA, url)
	body := []byte(`{"event":"article.published","article":{"id":"1","url":"` + url + `","title":"Title","status":"published"}}`)
	src.send(body, signed(src.secret, body, time.Now())).Expect(200)
	f.drain()
	if len(f.events) != 1 || f.events[0].Event != integrations.EventPublished {
		t.Fatalf("events = %+v", f.events)
	}
}
