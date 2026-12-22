package analytics

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kittithon-p/dream-social/internal/locales"
)

func TestExportLanguages(t *testing.T) {
	n := int64(12)
	p := &Post{BrandName: "Example", AccountName: "Page", Provider: "youtube", Title: "Opening hours ร้านเปิดแล้ว", PublishedAt: time.Now(), zone: "UTC", ToDate: true}
	p.period[mLikes] = &n
	table := func(locale string) Table {
		return PostTable([]*Post{p}, time.Now().AddDate(0, 0, -7), time.Now(), true, locale)
	}
	en, th := table("en"), table("th")
	if !slices.Equal(en.Keys, th.Keys) || len(en.Keys) != len(en.Headers) || len(en.Rows[0]) != len(en.Keys) || en.Keys[0] != "published_at" {
		t.Fatalf("keys = %v / %v", en.Keys, th.Keys)
	}
	if en.Headers[1] != "Brand" || th.Headers[1] != "แบรนด์" || en.Title == th.Title || len(th.Notes) != 3 {
		t.Fatalf("headers = %q / %q, %d notes", en.Headers[1], th.Headers[1], len(th.Notes))
	}
	if fr := table("fr-CA"); fr.Headers[1] == "" || strings.HasPrefix(fr.Headers[1], "reports.") {
		t.Fatalf("no fallback: %q", fr.Headers[1])
	}
	if got := en.WithKeyHeadings().Headers; !slices.Equal(got, en.Keys) {
		t.Fatalf("key headings = %v", got)
	}
	// Every text of this package exists in English and Thai.
	keys := []string{"title", "note_na", "note_simulated", "note_youtube", "no_data", "best_times.not_enough_data", "best_times.correlation"}
	for _, k := range postColumns {
		keys = append(keys, "column."+k)
	}
	for _, k := range keys {
		e, eok := locales.T("en", "reports.analytics."+k, nil, "")
		h, hok := locales.T("th", "reports.analytics."+k, nil, "")
		if !eok || !hok || e == h {
			t.Errorf("%s: %q / %q", k, e, h)
		}
	}
	if dir := os.Getenv("ANALYTICS_SAMPLE_DIR"); dir != "" {
		f, err := os.Create(dir + "/sample.pdf")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if err := WritePDF(f, th); err != nil {
			t.Fatal(err)
		}
	}
}
