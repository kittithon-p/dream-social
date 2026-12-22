package automation_test

import (
	"context"
	"strings"
	"testing"
)

// A sheet row without a link has an address inside the sheet; a rule with the default template must not post it.
func TestSheetAddressIsNeverPosted(t *testing.T) {
	f := setup(t, nil)
	f.rule("article_published", nil, map[string]any{"type": "create_draft"})
	ev := f.article("หัวข้อ")
	f.exec("UPDATE articles SET url = 'https://docs.google.com/spreadsheets/d/abc/edit#key=1' WHERE id = $1", ev.ArticleID)
	if err := f.svc.OnArticle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	got := f.scalar("SELECT v.caption || '|' || COALESCE(v.link_url, '') FROM post_versions v")
	if strings.Contains(got, "docs.google") || !strings.HasPrefix(got, "หัวข้อ") {
		t.Fatal(got)
	}
}
