package compose

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/social"
)

// The adapters refuse a title of their own that is too long; the person writing has to hear of it before that.
func TestATitleTheAdapterRefusesIsReported(t *testing.T) {
	for name, c := range map[string]struct {
		provider, media, title string
		count, limit           int // 0 = no issue
	}{
		"pinterest 101":             {social.Pinterest, "image", strings.Repeat("ก", 101), 101, 100},
		"pinterest 100":             {social.Pinterest, "image", strings.Repeat("ก", 100), 0, 0},
		"pinterest title from text": {social.Pinterest, "image", "", 0, 0},
		"tiktok photo 92 units":     {social.TikTok, "image", strings.Repeat("😀", 46), 92, 90},
		"tiktok photo 90 units":     {social.TikTok, "image", strings.Repeat("😀", 45), 0, 0},
		"tiktok video has none":     {social.TikTok, "video", strings.Repeat("a", 91), 0, 0},
	} {
		for _, strict := range []bool{false, true} {
			options := map[string]any{}
			if c.title != "" {
				options["title"] = c.title
			}
			_, issues := Check(Content{ContentKind: "feed", Caption: strings.Repeat("x", 300),
				Targets: []Target{{SocialAccountID: uuid.New(), Provider: c.provider, Format: "feed", Options: options}},
				Media:   []Media{{AssetID: uuid.New(), Kind: c.media, Status: "ready"}},
			}, "", strict)
			var found []Issue
			for _, is := range issues {
				if is.Code == "caption_too_long" {
					found = append(found, is)
				}
			}
			severity := SeverityWarning
			if strict {
				severity = SeverityError
			}
			switch {
			case c.limit == 0:
				if len(found) != 0 {
					t.Errorf("%s: %+v", name, found)
				}
			case len(found) != 1 || found[0].Severity != severity || found[0].Params["count"] != c.count || found[0].Params["limit"] != c.limit || found[0].Params["part"] != "title":
				t.Errorf("%s (strict %v): issues = %+v, want a %s for a title of %d with a limit of %d", name, strict, issues, severity, c.count, c.limit)
			}
		}
	}
}
