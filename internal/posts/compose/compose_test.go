package compose

import (
	"bytes"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/tiktok"
)

func TestBuildLinkUTM(t *testing.T) {
	got, err := BuildLink("https://www.sunnybooks.example/tcas/round3?ref=home&utm_source=old", map[string]string{"utm_campaign": "tcas69", "utm_content": "{provider}-poster"}, "facebook", "")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(got)
	q := u.Query()
	if q.Get("utm_source") != "facebook" || q.Get("utm_medium") != "social" || q.Get("utm_campaign") != "tcas69" || q.Get("utm_content") != "facebook-poster" || q.Get("ref") != "home" {
		t.Fatalf("link = %s", got)
	}
	// No UTM and no campaign default: link untouched.
	if got, _ := BuildLink("https://x.test/a?b=1", nil, "x", ""); got != "https://x.test/a?b=1" {
		t.Fatalf("untouched = %s", got)
	}
	// Campaign default only.
	if got, _ := BuildLink("https://x.test/a", nil, "threads", "admission"); !strings.Contains(got, "utm_campaign=admission") || !strings.Contains(got, "utm_source=threads") {
		t.Fatalf("campaign default = %s", got)
	}
	// Every parameter survives, written as browsers write it (the same case is in apps/web/tests/composer-render.test.ts).
	if got, _ := BuildLink("https://x.test/item?variants=red;blue&off=100%&q=%E0%B8%81+x&flag&&a=1&a=2#top", nil, "x", "sale"); got != "https://x.test/item?a=1&a=2&flag=&off=100%25&q=%E0%B8%81+x&utm_campaign=sale&utm_medium=social&utm_source=x&variants=red%3Bblue#top" {
		t.Fatalf("odd parameters = %s", got)
	}
	if _, err := BuildLink("javascript:alert(1)", nil, "x", ""); err == nil {
		t.Fatal("non-http link accepted")
	}
}

func TestHashIsCanonical(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	m := uuid.New()
	c1 := Content{ContentKind: "feed", Caption: "สวัสดี TCAS\r\n", Hashtags: []string{"#TCAS69", "tcas69", "dek69"},
		Targets: []Target{{SocialAccountID: a, Format: "feed"}, {SocialAccountID: b, Format: "feed"}}, Media: []Media{{AssetID: m, Position: 0}}}
	c2 := Content{ContentKind: "feed", Caption: "สวัสดี TCAS", Hashtags: []string{"TCAS69", "dek69"},
		Targets: []Target{{SocialAccountID: b, Format: "feed", Options: map[string]any{}}, {SocialAccountID: a, Format: "feed"}}, Media: []Media{{AssetID: m, Position: 0, Crop: map[string]any{}}}}
	if !bytes.Equal(c1.Hash(), c2.Hash()) {
		t.Fatal("equivalent content hashes differ")
	}
	for name, mut := range map[string]func(*Content){
		"caption":  func(c *Content) { c.Caption += "!" },
		"target":   func(c *Content) { c.Targets = c.Targets[:1] },
		"format":   func(c *Content) { c.Targets[0].Format = "story" },
		"media":    func(c *Content) { c.Media[0].AssetID = uuid.New() },
		"alt":      func(c *Content) { c.Media[0].AltText = "alt" },
		"link":     func(c *Content) { c.LinkURL = "https://x.test" },
		"override": func(c *Content) { s := "IG"; c.Overrides = map[string]Override{"instagram": {Caption: &s}} },
		"expiry":   func(c *Content) { t := time.Now(); c.ExpiresAt = &t },
	} {
		c := c2
		c.Targets = append([]Target{}, c2.Targets...)
		c.Media = append([]Media{}, c2.Media...)
		mut(&c)
		if bytes.Equal(c.Hash(), c2.Hash()) {
			t.Errorf("%s change does not change the hash", name)
		}
	}
}

func TestRenderTargetOverridesHashtagsAndLink(t *testing.T) {
	acct := uuid.New()
	ig := "แคปชันสำหรับ IG #TCAS69"
	c := Content{Caption: "ข่าว TCAS รอบ 3", FirstComment: "ลิงก์ในคอมเมนต์", LinkURL: "https://www.sunnybooks.example/news", UTM: map[string]string{"utm_campaign": "r3"},
		Hashtags: []string{"TCAS69", "dek69"}, Overrides: map[string]Override{social.Instagram: {Caption: &ig}}}
	r := RenderTarget(c, Target{SocialAccountID: acct, Provider: social.Instagram, Format: "feed"}, "")
	if r.Caption != "แคปชันสำหรับ IG #TCAS69\n\n#dek69" || r.FirstComment != "ลิงก์ในคอมเมนต์" || !strings.Contains(r.LinkURL, "utm_source=instagram") {
		t.Fatalf("instagram = %+v", r)
	}
	x := RenderTarget(c, Target{SocialAccountID: acct, Provider: social.X, Format: "feed"}, "")
	if !strings.HasSuffix(x.Caption, x.LinkURL) || !strings.Contains(x.LinkURL, "utm_source=x") || x.CharLimit != 280 {
		t.Fatalf("x = %+v", x)
	}
	own := "เฉพาะบัญชีนี้"
	tr := RenderTarget(c, Target{SocialAccountID: acct, Provider: social.Facebook, Format: "feed", Caption: &own}, "")
	if !strings.HasPrefix(tr.Caption, own) {
		t.Fatalf("target override = %q", tr.Caption)
	}
}

// A tag the caption already carries is not added again, also when it holds "-" or "." (the same cases are in
// apps/web/tests/composer-render.test.ts).
func TestRenderTargetDoesNotRepeatAWrittenHashtag(t *testing.T) {
	for _, c := range []struct{ caption, tag, want string }{
		{"Big news #COVID-19 update", "COVID-19", "Big news #COVID-19 update"},
		{"Version #V1.0 is out", "v1.0", "Version #V1.0 is out"},
		{"Version #v1.0.", "v1.0", "Version #v1.0."},
		{"Big news #COVID-1984", "COVID-19", "Big news #COVID-1984\n\n#COVID-19"},
		{"Version #v1.0.1", "v1.0", "Version #v1.0.1\n\n#v1.0"},
		{"On #sale-now", "sale", "On #sale-now"},
	} {
		r := RenderTarget(Content{Caption: c.caption, Hashtags: []string{c.tag}}, Target{Provider: social.Facebook, Format: "feed"}, "")
		if r.Caption != c.want {
			t.Errorf("%q + %q = %q, want %q", c.caption, c.tag, r.Caption, c.want)
		}
	}
}

func TestCharacterCounting(t *testing.T) {
	// Thai combining vowels/tone marks are not separate graphemes.
	if n := Graphemes("ที่นี่"); n != 2 { // ที่ + นี่ (6 code points)
		t.Fatalf("graphemes(ที่นี่) = %d", n)
	}
	if n := Graphemes("👩‍💻ok"); n != 3 {
		t.Fatalf("graphemes(zwj) = %d", n)
	}
	if n := XWeighted("สวัสดี https://example.com/very/long/path"); n != 6+1+23 {
		t.Fatalf("x weighted = %d", n)
	}
	if n := XWeighted("日本"); n != 4 {
		t.Fatalf("x cjk = %d", n)
	}
	if n := ThreadsCount("a😀"); n != 5 {
		t.Fatalf("threads emoji = %d", n)
	}
}

func TestCheckCapabilities(t *testing.T) {
	acct := uuid.New()
	img := Media{AssetID: uuid.New(), Kind: "image", Status: "ready"}
	vid := Media{AssetID: uuid.New(), Kind: "video", Status: "ready"}
	cases := []struct {
		name     string
		provider string
		format   string
		media    []Media
		wantCode string
	}{
		{"instagram text-only", social.Instagram, "feed", nil, "capability_not_supported"},
		{"tiktok text-only", social.TikTok, "feed", nil, "capability_not_supported"},
		{"threads reel", social.Threads, "reel", []Media{vid}, "capability_not_supported"},
		{"instagram reel without video", social.Instagram, "reel", []Media{img}, "video_required"},
		{"x five images", social.X, "feed", []Media{img, img, img, img, img}, "too_many_media"},
		{"instagram carousel of one", social.Instagram, "carousel", []Media{img}, "too_few_media"},
		{"media not ready", social.Facebook, "feed", []Media{{AssetID: uuid.New(), Kind: "image", Status: "processing"}}, "media_not_ready"},
	}
	for _, tc := range cases {
		c := Content{Caption: "x", Targets: []Target{{SocialAccountID: acct, Provider: tc.provider, Format: tc.format}}, Media: tc.media}
		_, issues := Check(c, "", true)
		found := false
		for _, is := range issues {
			if is.Code == tc.wantCode && is.Severity == SeverityError && is.Message != "" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: issues = %+v", tc.name, issues)
		}
	}
	// Valid: Facebook text, Instagram single image, Threads text.
	for _, ok := range []Target{{SocialAccountID: acct, Provider: social.Facebook, Format: "feed"}, {SocialAccountID: acct, Provider: social.Threads, Format: "text"}} {
		if _, issues := Check(Content{Caption: "hello", Targets: []Target{ok}}, "", true); HasErrors(issues) {
			t.Errorf("%s: %+v", ok.Provider, issues)
		}
	}
	if _, issues := Check(Content{Caption: "hi", Targets: []Target{{SocialAccountID: acct, Provider: social.Instagram, Format: "feed"}}, Media: []Media{img}}, "", true); HasErrors(issues) {
		t.Errorf("instagram image: %+v", issues)
	}
	// Too long for X.
	if _, issues := Check(Content{Caption: strings.Repeat("ก", 281), Targets: []Target{{SocialAccountID: acct, Provider: social.X, Format: "text"}}}, "", false); !HasErrors(issues) {
		t.Error("281 chars accepted for X")
	}
}

// A video that was kept as uploaded is a warning, not an error: most platforms may still take it.
func TestUnconvertedVideoWarns(t *testing.T) {
	if got := UnconvertedReason([]byte(`{"video":{"status":"unconverted","reason":"ffmpeg_missing"}}`)); got != "ffmpeg_missing" {
		t.Fatal(got)
	}
	for _, meta := range []string{`{"video":{"status":"converted"}}`, `{}`, ``} {
		if got := UnconvertedReason([]byte(meta)); got != "" {
			t.Fatalf("%q = %q", meta, got)
		}
	}
	acct := uuid.New()
	c := Content{Caption: "x", Targets: []Target{{SocialAccountID: acct, Provider: social.Facebook, Format: "feed"}},
		Media: []Media{{AssetID: uuid.New(), Kind: "video", Status: "ready", Unconverted: "ffmpeg_missing"}}}
	_, issues := Check(c, "", true)
	for _, i := range issues {
		if i.Code == "video_not_converted" && i.Severity == SeverityWarning {
			return
		}
	}
	t.Fatalf("issues = %+v", issues)
}

// The question before publishing shows these: a setting of the API may send people somewhere else, or show the video to nobody.
func TestTheSettingsOfAnAccountAreShown(t *testing.T) {
	render := func(provider string, options map[string]any) Rendered {
		return RenderTarget(Content{Caption: "Open today\nCome in", LinkURL: "https://example.com/a"}, Target{Provider: provider, Format: "feed", Options: options}, "")
	}
	if r := render(social.GoogleBusiness, nil); !strings.HasPrefix(r.LinkURL, "https://example.com/a") || len(r.Options) != 0 {
		t.Errorf("no settings = %+v", r)
	}
	if r := render(social.GoogleBusiness, map[string]any{"cta_type": "SHOP", "cta_url": "https://example.com/b"}); r.LinkURL != "https://example.com/b" || r.Options["cta_type"] != "SHOP" {
		t.Errorf("own link = %+v", r)
	}
	if r := render(social.GoogleBusiness, map[string]any{"cta_type": "call", "cta_url": "https://example.com/b"}); r.LinkURL != "" {
		t.Errorf("a button that calls = %+v", r)
	}
	if r := render(social.YouTube, nil); r.Options["title"] != "Open today" || r.Options["privacy_level"] != "private" {
		t.Errorf("youtube defaults = %+v", r.Options)
	}
	given := map[string]any{"title": "Mine", "privacy_level": "public"}
	if r := render(social.YouTube, given); r.Options["title"] != "Mine" || r.Options["privacy_level"] != "public" {
		t.Errorf("youtube settings = %+v", r.Options)
	}
	given["scheduled_publish_time"] = "2027-01-02T03:04:05Z"
	if r := render(social.YouTube, given); r.Options["privacy_level"] != "private" || given["privacy_level"] != "public" {
		t.Errorf("planned on youtube = %+v, given = %+v", r.Options, given)
	}
	// A time is shown however it was written; what no adapter can read is not sent, so nobody is told about it.
	for _, c := range []struct{ given, want any }{
		{"2027-01-15T15:00:00+07:00", "2027-01-15T08:00:00Z"}, {float64(1800000000), "2027-01-15T08:00:00Z"}, {"1800000000", "2027-01-15T08:00:00Z"},
		{"soon", nil}, {"", nil}, {float64(0), nil}, {nil, nil},
	} {
		for _, provider := range []string{social.YouTube, social.Facebook, social.GoogleBusiness} {
			r := render(provider, map[string]any{"privacy_level": "public", "scheduled_publish_time": c.given})
			got, there := r.Options["scheduled_publish_time"]
			if got != c.want || there != (c.want != nil) || (provider == social.YouTube && (r.Options["privacy_level"] == "private") != there) {
				t.Errorf("%s at %v = %+v", provider, c.given, r.Options)
			}
		}
	}
}

// Whoever publishes reads these settings first: one that the platform is not told must not be among them.
func TestOnlySettingsThatAreSentAreShown(t *testing.T) {
	all := map[string]any{"scheduled_publish_time": "2027-01-15T08:00:00Z", "title": "Mine", "visibility": "private", "privacy_level": "private", "allow_duet": true, "unknown": 1}
	for _, c := range []struct {
		provider, format string
		kinds            []string
		want             string
	}{
		{social.X, "feed", nil, ""},
		{social.Facebook, "feed", nil, "scheduled_publish_time"},
		{social.Facebook, "feed", []string{"image"}, ""},
		{social.Facebook, "feed", []string{"image", "image"}, "scheduled_publish_time"},
		{social.Facebook, "feed", []string{"video"}, "title"},
		{social.Facebook, "reel", []string{"video"}, "scheduled_publish_time"},
		{social.Facebook, "story", []string{"video"}, ""},
		{social.TikTok, "feed", []string{"image"}, "privacy_level title"},
		{social.TikTok, "video", []string{"video"}, "allow_duet privacy_level"},
		{social.Mastodon, "feed", nil, "visibility"},
		{"unheard_of", "feed", nil, ""},
	} {
		content := Content{Caption: "Hello"}
		for i, kind := range c.kinds {
			content.Media = append(content.Media, Media{AssetID: uuid.New(), Kind: kind, Position: i})
		}
		r := RenderTarget(content, Target{Provider: c.provider, Format: c.format, Options: all}, "")
		if got := strings.Join(slices.Sorted(maps.Keys(r.Options)), " "); got != c.want {
			t.Errorf("%s %s %v = %q, want %q", c.provider, c.format, c.kinds, got, c.want)
		}
	}
}

// The adapters convert what the API was given; the question before publishing shows the outcome and not the input.
func TestSettingsAreShownAsTheyAreRead(t *testing.T) {
	audited := map[string]bool{tiktok.FlagAudited: true}
	for _, c := range []struct {
		provider, kind string
		flags          map[string]bool
		given, want    map[string]any
	}{
		{social.YouTube, "video", nil, map[string]any{"made_for_kids": 1, "synthetic_media": "yes", "paid_promotion": "true", "tags": "a,b", "title": true},
			map[string]any{"made_for_kids": false, "synthetic_media": false, "paid_promotion": true, "tags": []string{"a", "b"}, "title": "Hello", "privacy_level": "private"}},
		{social.YouTube, "video", nil, nil, map[string]any{"title": "Hello", "privacy_level": "private"}},
		{social.Mastodon, "", nil, map[string]any{"sensitive": 1, "visibility": false, "language": 5}, map[string]any{"language": "5"}},
		{social.Mastodon, "", nil, map[string]any{"sensitive": "1"}, map[string]any{"sensitive": true}},
		{social.Instagram, "video", nil, map[string]any{"share_to_feed": 0}, map[string]any{}},
		{social.LineOA, "", nil, map[string]any{"notification_disabled": 1}, map[string]any{"notification_disabled": false}},
		{social.Bluesky, "", nil, map[string]any{"langs": []any{"th", "en", 3, "ja", "de"}}, map[string]any{"langs": []string{"th", "en", "ja"}}},
		{social.GoogleBusiness, "", nil, map[string]any{"cta_type": "shop"}, map[string]any{"cta_type": "SHOP"}},
		{social.Pinterest, "image", nil, map[string]any{"board_id": 12.0}, map[string]any{"board_id": "12", "title": "Hello"}},
		{social.LinkedIn, "video", nil, nil, map[string]any{"title": "Hello"}},
		{social.LinkedIn, "", nil, map[string]any{"title": "Mine"}, map[string]any{}},
		{social.TikTok, "image", audited, map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE"}, map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE", "title": "Hello"}},
		{social.TikTok, "video", nil, map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE", "allow_comment": 1}, map[string]any{"privacy_level": tiktok.SelfOnly, "allow_comment": false}},
	} {
		content := Content{Caption: "Hello\nCome in"}
		if c.kind != "" {
			content.Media = []Media{{AssetID: uuid.New(), Kind: c.kind}}
		}
		if r := RenderTarget(content, Target{Provider: c.provider, Format: "feed", Options: c.given, Flags: c.flags}, ""); !reflect.DeepEqual(r.Options, c.want) {
			t.Errorf("%s %v = %#v, want %#v", c.provider, c.given, r.Options, c.want)
		}
	}
}

// An adapter that learns a new setting has to be named here too, or nobody sees the setting before publishing.
func TestAdapterSettingsMatchTheAdapters(t *testing.T) {
	read := regexp.MustCompile(`(?:Opt(Bool|Time|Strings|String)\([a-z.]*)?Options(?:, |\[)"([a-z_]+)"`)
	sample := map[string]map[string]any{"Bool": {"k": "true"}, "Time": {"k": 1800000000.0}, "Strings": {"k": []any{"a"}}, "String": {"k": "a"}}
	kind := map[string]any{"Bool": true, "Time": "2027-01-15T08:00:00Z", "Strings": []string{"a"}, "String": "a"}
	for provider, settings := range adapterSettings {
		dir := filepath.Join("..", "..", "social", strings.ReplaceAll(provider, "_", ""))
		if provider == social.BufferIG {
			dir = filepath.Join("..", "..", "social", "buffer") // one adapter for every network behind Buffer
		}
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no adapter in %s (%v)", provider, dir, err)
		}
		var source strings.Builder
		for _, file := range files {
			if !strings.HasSuffix(file, "_test.go") {
				b, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				source.Write(b)
			}
		}
		for _, m := range read.FindAllStringSubmatch(source.String(), -1) {
			s, ok := settings[m[2]]
			if !ok {
				t.Errorf("%s reads %s, which is not in adapterSettings", provider, m[2])
			} else if m[1] != "" {
				if got := s.read(sample[m[1]], "k"); !reflect.DeepEqual(got, kind[m[1]]) && got != "A" {
					t.Errorf("%s reads %s with Opt%s, adapterSettings makes it %v", provider, m[2], m[1], got)
				}
			}
		}
		for name := range settings {
			if !strings.Contains(source.String(), `"`+name+`"`) {
				t.Errorf("%s does not read %s", provider, name)
			}
		}
	}
}

func TestTheLinkIsInTheTextOnce(t *testing.T) {
	const link = "https://example.com/news"
	utm := map[string]string{"utm_content": "post"}
	for _, provider := range []string{social.X, social.Threads, social.Bluesky, social.Mastodon, social.LineOA, social.LinkedIn, social.YouTube} {
		added := RenderTarget(Content{Caption: "News", LinkURL: link, UTM: utm}, Target{Provider: provider, Format: "feed"}, "")
		if added.Caption != "News\n"+added.LinkURL || !strings.Contains(added.LinkURL, "utm_content=post") {
			t.Errorf("%s: link added = %+v", provider, added)
		}
		// Written by hand: the adapters look for the link in the text and would add a tagged one again.
		written := RenderTarget(Content{Caption: "News " + link, LinkURL: link, UTM: utm}, Target{Provider: provider, Format: "feed"}, "")
		if written.Caption != "News "+link || written.LinkURL != link {
			t.Errorf("%s: link written = %+v", provider, written)
		}
	}
	card := RenderTarget(Content{Caption: "News " + link, LinkURL: link, UTM: utm}, Target{Provider: social.Facebook, Format: "feed"}, "")
	if card.Caption != "News "+link || !strings.Contains(card.LinkURL, "utm_source=facebook") {
		t.Errorf("facebook = %+v", card)
	}
}

// YouTube refuses a video without a title for good, after the post was approved.
func TestAVideoNeedsATitle(t *testing.T) {
	video := []Media{{AssetID: uuid.New(), Kind: "video", Status: "ready", DurationMs: 9000, Width: 1080, Height: 1920}}
	for name, c := range map[string]struct {
		caption, link string
		options       map[string]any
		want          bool
	}{
		"neither text nor title":  {"", "", nil, true},
		"title from the text":     {"Our new menu\nCome in", "", nil, false},
		"title from the link":     {"", "https://example.com/menu", nil, false},
		"title of its own":        {"", "", map[string]any{"title": "Menu"}, false},
		"blank title of its own":  {"Our new menu", "", map[string]any{"title": "  "}, true},
		"title that is too long":  {"Our new menu", "", map[string]any{"title": strings.Repeat("ก", 101)}, true},
		"title as long as it may": {"Our new menu", "", map[string]any{"title": strings.Repeat("ก", 100)}, false},
	} {
		content := Content{Caption: c.caption, LinkURL: c.link, Media: video, Targets: []Target{{SocialAccountID: uuid.New(), Provider: social.YouTube, Format: social.FormatVideo,
			AccountStatus: "active", AccountName: "Cafe", Options: c.options}}}
		for _, strict := range []bool{false, true} {
			_, issues := Check(content, "", strict)
			found := false
			for _, i := range issues {
				if i.Code == "video_title_invalid" {
					found = true
					if (i.Severity == SeverityError) != strict {
						t.Errorf("%s, strict %v: severity %s", name, strict, i.Severity)
					}
				}
			}
			if found != c.want {
				t.Errorf("%s, strict %v: found %v", name, strict, found)
			}
		}
	}
}

// TikTok refuses a post nobody chose an audience for, and paid content only its owner can see.
func TestTikTokNeedsAnAudience(t *testing.T) {
	video := []Media{{AssetID: uuid.New(), Kind: "video", Status: "ready", DurationMs: 9000, Width: 1080, Height: 1920}}
	for name, c := range map[string]struct {
		options map[string]any
		audited bool
		want    string
	}{
		"nothing chosen":                  {nil, true, "privacy_level_required"},
		"chosen":                          {map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE", "brand_content": true}, true, ""},
		"paid content for oneself":        {map[string]any{"privacy_level": "SELF_ONLY", "brand_content": true}, true, "branded_content_private"},
		"app without a review":            {nil, false, ""},
		"advertising, for whom unknown":   {map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE", "commercial_content": true, "brand_content": false}, true, "commercial_content_unclear"},
		"advertising for oneself":         {map[string]any{"privacy_level": "SELF_ONLY", "commercial_content": true, "brand_organic": true}, true, ""},
		"for everybody, without a review": {map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE"}, false, "privacy_level_unreviewed"},
		"for oneself, without a review":   {map[string]any{"privacy_level": "SELF_ONLY"}, false, ""},
		"paid content, without a review":  {map[string]any{"privacy_level": "PUBLIC_TO_EVERYONE", "brand_content": true}, false, "branded_content_private"},
	} {
		content := Content{Caption: "Hi", Media: video, Targets: []Target{{SocialAccountID: uuid.New(), Provider: social.TikTok, Format: social.FormatReel,
			AccountStatus: "active", AccountName: "Cafe", Options: c.options, Flags: map[string]bool{tiktok.FlagAudited: c.audited}}}}
		for _, strict := range []bool{false, true} {
			_, issues := Check(content, "", strict)
			found := ""
			for _, i := range issues {
				if i.Code == "privacy_level_required" || i.Code == "privacy_level_unreviewed" || i.Code == "branded_content_private" || i.Code == "commercial_content_unclear" {
					found = i.Code
					if (i.Severity == SeverityError) != strict {
						t.Errorf("%s, strict %v: severity %s", name, strict, i.Severity)
					}
				}
			}
			if found != c.want {
				t.Errorf("%s, strict %v: %q, want %q", name, strict, found, c.want)
			}
		}
	}
}

// A LINE broadcast takes five messages, and the text is one of them (docs/SOCIAL_API_MATRIX.md).
func TestALineBroadcastCountsItsTextAsAMessage(t *testing.T) {
	img := func() Media { return Media{AssetID: uuid.New(), Kind: "image", Status: "ready"} }
	for name, c := range map[string]struct {
		content Content
		max     int // 0: nothing is too many
	}{
		"five pictures and a text": {Content{Caption: "news", Media: []Media{img(), img(), img(), img(), img()}}, 4},
		"five pictures and a link": {Content{LinkURL: "https://x.test/a", Media: []Media{img(), img(), img(), img(), img()}}, 4},
		"five pictures alone":      {Content{Media: []Media{img(), img(), img(), img(), img()}}, 0},
		"four pictures and a text": {Content{Caption: "news", Media: []Media{img(), img(), img(), img()}}, 0},
	} {
		c.content.ContentKind = "carousel"
		c.content.Targets = []Target{{SocialAccountID: uuid.New(), Provider: social.LineOA, Format: "carousel"}}
		_, issues := Check(c.content, "", false)
		got := 0
		for _, is := range issues {
			if is.Code == "too_many_media" {
				got, _ = is.Params["max"].(int)
			}
		}
		if got != c.max {
			t.Errorf("%s: at most %d, want %d", name, got, c.max)
		}
	}
}

func TestAPinterestDescriptionTakes800Characters(t *testing.T) {
	for length, ok := range map[int]bool{501: true, 800: true, 801: false} {
		content := Content{ContentKind: "feed", Caption: strings.Repeat("a", length), Targets: []Target{{SocialAccountID: uuid.New(), Provider: social.Pinterest, Format: "feed"}}}
		_, issues := Check(content, "", false)
		if got := !slices.ContainsFunc(issues, func(is Issue) bool { return is.Code == "caption_too_long" }); got != ok {
			t.Errorf("%d characters: accepted %v, want %v", length, got, ok)
		}
	}
}
