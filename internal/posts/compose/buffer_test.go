package compose

import (
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/social"
)

func codes(issues []Issue) string {
	var out []string
	for _, i := range issues {
		if i.Severity == SeverityError {
			out = append(out, i.Code)
		}
	}
	return strings.Join(out, " ")
}

func ptr(s string) *string { return &s }

// Instagram through Buffer is counted as Buffer counts it: UTF-16 units, and a line break as two.
func TestBufferInstagramCounting(t *testing.T) {
	r := RenderTarget(Content{Caption: "ab\r\nc😀\n\nd"}, Target{Provider: social.BufferIG, Format: "feed"}, "")
	if r.CharCount != 12 || r.CharLimit != 2200 {
		t.Fatalf("count = %d/%d", r.CharCount, r.CharLimit)
	}
	// Direct Instagram is counted as before.
	if r := RenderTarget(Content{Caption: "ab\r\nc😀\n\nd"}, Target{Provider: social.Instagram, Format: "feed"}, ""); r.CharCount != 8 {
		t.Fatalf("direct instagram count = %d", r.CharCount)
	}
}

// The other rules of a post are those of Instagram.
func TestBufferInstagramHasTheRulesOfInstagram(t *testing.T) {
	image := Media{AssetID: uuid.New(), Kind: "image", Status: "ready"}
	video := Media{AssetID: uuid.New(), Kind: "video", Status: "ready"}
	var tags []string
	for i := range 31 {
		tags = append(tags, "t"+strings.Repeat("x", i))
	}
	for _, c := range []struct {
		name    string
		content Content
		format  string
		want    string
	}{
		{"image", Content{Caption: "hi", Media: []Media{image}}, "feed", ""},
		{"carousel", Content{Caption: "hi", Media: []Media{image, video}}, "carousel", ""},
		{"video", Content{Caption: "hi", Media: []Media{video}}, "feed", ""},
		{"reel", Content{Media: []Media{video}}, "reel", ""},
		{"story", Content{Media: []Media{image}}, "story", ""},
		{"text", Content{Caption: "hi"}, "feed", "capability_not_supported"},
		{"first comment", Content{Caption: "hi", FirstComment: "x", Media: []Media{image}}, "feed", "capability_not_supported"},
		{"too many", Content{Media: []Media{image, image, image, image, image, image, image, image, image, image, image}}, "carousel", "too_many_media"},
		{"two videos", Content{Media: []Media{video, video}}, "carousel", "too_many_videos"},
		{"hashtags", Content{Hashtags: tags, Media: []Media{image}}, "feed", "too_many_hashtags"},
		{"long", Content{Caption: strings.Repeat("a\n", 735), Media: []Media{image}}, "feed", "caption_too_long"},
	} {
		c.content.Targets = []Target{{Provider: social.BufferIG, Format: c.format}}
		_, issues := Check(c.content, "", true)
		if got := codes(issues); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBufferInstagramLinksAndSettings(t *testing.T) {
	content := Content{Caption: "hi", LinkURL: "https://www.sunnybooks.example/", UTM: map[string]string{"utm_content": "{provider}"},
		Media:     []Media{{AssetID: uuid.New(), Kind: "video"}},
		Overrides: map[string]Override{social.Instagram: {Caption: ptr("direct")}, social.BufferIG: {Caption: ptr("relayed")}}}
	r := RenderTarget(content, Target{Provider: social.BufferIG, Format: "reel", Options: map[string]any{"share_to_feed": false, "cover_url": "https://x.example/a.jpg"}}, "")
	u, err := url.Parse(r.LinkURL)
	if err != nil || u.Query().Get("utm_source") != "instagram" || u.Query().Get("utm_content") != "instagram" {
		t.Fatalf("link = %s", r.LinkURL)
	}
	// The text of the channel is its own; only settings the adapter reads are shown.
	if r.Caption != "relayed" || len(r.Options) != 1 || r.Options["share_to_feed"] != false {
		t.Fatalf("rendered = %+v", r)
	}
	if DefaultFormat(social.BufferIG) != social.FormatFeed {
		t.Fatal(DefaultFormat(social.BufferIG))
	}
}
