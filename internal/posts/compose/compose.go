// Package compose holds the pure content rules of the composer: content normalization and hashing (approval binds to
// the hash), per-target rendering (platform overrides, hashtags, UTM-tagged links), character counting with each
// platform's rules, and capability validation against the capability matrix (social.Load). It has no HTTP or
// database side effects except LoadVersion, so the publishing engine can reuse Render for the exact text it sends.
package compose

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
	"github.com/kittithon-p/dream-social/internal/social/tiktok"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Override is a per-provider (platform_overrides) or per-target text override.
type Override struct {
	Caption      *string `json:"caption,omitempty"`
	FirstComment *string `json:"first_comment,omitempty"`
}

// Target is one destination account of a version.
type Target struct {
	ID              uuid.UUID      `json:"id,omitempty"` // existing post_targets.id (zero for unsaved content)
	SocialAccountID uuid.UUID      `json:"social_account_id"`
	Provider        string         `json:"provider"`
	Format          string         `json:"content_format"`
	Options         map[string]any `json:"options"`
	Caption         *string        `json:"caption,omitempty"`
	FirstComment    *string        `json:"first_comment,omitempty"`
	AccountName     string         `json:"-"`
	AccountStatus   string         `json:"-"`
	// Flags are the capability flags of the account.
	Flags map[string]bool `json:"-"`
}

// Media is one attachment of a version.
type Media struct {
	AssetID         uuid.UUID      `json:"media_asset_id"`
	TargetAccountID *uuid.UUID     `json:"target_social_account_id,omitempty"`
	Position        int            `json:"position"`
	AltText         string         `json:"alt_text"`
	Crop            map[string]any `json:"crop,omitempty"`
	Kind            string         `json:"-"`
	Status          string         `json:"-"`
	MimeType        string         `json:"-"`
	SizeBytes       int64          `json:"-"`
	Width           int            `json:"-"`
	Height          int            `json:"-"`
	DurationMs      int            `json:"-"`
	// Unconverted is why a video was kept as uploaded although platforms may refuse it (see internal/media).
	Unconverted string `json:"-"`
}

// UnconvertedReason reads that reason from a media asset's metadata; "" when the file is fine or not a video.
func UnconvertedReason(metadata []byte) string {
	var m struct {
		Video struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"video"`
	}
	if json.Unmarshal(metadata, &m) != nil || m.Video.Status != "unconverted" {
		return ""
	}
	return m.Video.Reason
}

// Content is everything that defines a post version.
type Content struct {
	ContentKind  string              `json:"content_kind"`
	CampaignID   *uuid.UUID          `json:"campaign_id"`
	ExpiresAt    *time.Time          `json:"expires_at"`
	Caption      string              `json:"caption"`
	FirstComment string              `json:"first_comment"`
	LinkURL      string              `json:"link_url"`
	UTM          map[string]string   `json:"utm"`
	Hashtags     []string            `json:"hashtags"`
	Overrides    map[string]Override `json:"platform_overrides"`
	Targets      []Target            `json:"targets"`
	Media        []Media             `json:"media"`
}

// NormalizeText applies NFC, LF line endings and trims trailing spaces of the whole text.
func NormalizeText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(norm.NFC.String(s))
}

func normPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := NormalizeText(*p)
	return &v
}

// Normalize returns a canonical copy: normalized text, hashtags without '#', de-duplicated, targets sorted by
// account and media by (target, position).
func (c Content) Normalize() Content {
	out := c
	out.Caption, out.FirstComment, out.LinkURL = NormalizeText(c.Caption), NormalizeText(c.FirstComment), strings.TrimSpace(c.LinkURL)
	out.Hashtags = NormalizeHashtags(c.Hashtags)
	out.UTM = map[string]string{}
	for k, v := range c.UTM {
		if v = strings.TrimSpace(v); v != "" {
			out.UTM[k] = v
		}
	}
	out.Overrides = map[string]Override{}
	for k, o := range c.Overrides {
		o = Override{Caption: normPtr(o.Caption), FirstComment: normPtr(o.FirstComment)}
		if o.Caption != nil || o.FirstComment != nil {
			out.Overrides[k] = o
		}
	}
	out.Targets = make([]Target, len(c.Targets))
	for i, t := range c.Targets {
		t.Caption, t.FirstComment = normPtr(t.Caption), normPtr(t.FirstComment)
		if t.Options == nil {
			t.Options = map[string]any{}
		}
		out.Targets[i] = t
	}
	sort.SliceStable(out.Targets, func(i, j int) bool {
		return out.Targets[i].SocialAccountID.String() < out.Targets[j].SocialAccountID.String()
	})
	out.Media = make([]Media, len(c.Media))
	for i, m := range c.Media {
		m.AltText = NormalizeText(m.AltText)
		if m.Crop == nil {
			m.Crop = map[string]any{}
		}
		out.Media[i] = m
	}
	sort.SliceStable(out.Media, func(i, j int) bool {
		a, b := targetKey(out.Media[i].TargetAccountID), targetKey(out.Media[j].TargetAccountID)
		if a != b {
			return a < b
		}
		return out.Media[i].Position < out.Media[j].Position
	})
	return out
}

func targetKey(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// NormalizeHashtags strips '#', spaces and duplicates (case-insensitive), keeping order.
func NormalizeHashtags(tags []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(norm.NFC.String(t)), "#"))
		t = strings.Join(strings.Fields(t), "")
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	return out
}

// Hash is the SHA-256 of the canonical JSON of the normalized content (text, link, UTM, hashtags, overrides, kind,
// expiry, targets with formats/options/overrides, media with positions/alt text/crop). Approval binds to it.
func (c Content) Hash() []byte {
	n := c.Normalize()
	type ht struct {
		Account      uuid.UUID      `json:"a"`
		Format       string         `json:"f"`
		Options      map[string]any `json:"o"`
		Caption      *string        `json:"c"`
		FirstComment *string        `json:"fc"`
	}
	type hm struct {
		Asset    uuid.UUID      `json:"a"`
		Target   *uuid.UUID     `json:"t"`
		Position int            `json:"p"`
		Alt      string         `json:"alt"`
		Crop     map[string]any `json:"crop"`
	}
	doc := struct {
		Kind      string              `json:"kind"`
		Campaign  *uuid.UUID          `json:"campaign"`
		ExpiresAt *int64              `json:"exp"`
		Caption   string              `json:"caption"`
		First     string              `json:"first"`
		Link      string              `json:"link"`
		UTM       map[string]string   `json:"utm"`
		Hashtags  []string            `json:"tags"`
		Overrides map[string]Override `json:"ovr"`
		Targets   []ht                `json:"targets"`
		Media     []hm                `json:"media"`
	}{Kind: n.ContentKind, Campaign: n.CampaignID, Caption: n.Caption, First: n.FirstComment, Link: n.LinkURL, UTM: n.UTM, Hashtags: n.Hashtags, Overrides: n.Overrides}
	if n.ExpiresAt != nil {
		u := n.ExpiresAt.Unix()
		doc.ExpiresAt = &u
	}
	for _, t := range n.Targets {
		doc.Targets = append(doc.Targets, ht{t.SocialAccountID, t.Format, t.Options, t.Caption, t.FirstComment})
	}
	for _, m := range n.Media {
		doc.Media = append(doc.Media, hm{m.AssetID, m.TargetAccountID, m.Position, m.AltText, m.Crop})
	}
	raw, _ := json.Marshal(doc) // map keys are sorted by encoding/json
	sum := sha256.Sum256(raw)
	return sum[:]
}

// UTMKeys are the query parameters the UTM builder may set.
var UTMKeys = []string{"utm_source", "utm_medium", "utm_campaign", "utm_content", "utm_term"}

// BuildLink appends UTM parameters to rawURL for one provider. Nothing is added when utm is empty and the campaign has
// no utm_campaign. Defaults: utm_source = provider, utm_medium = social, utm_campaign = campaign value. "{provider}"
// inside a value is replaced. Existing parameters with the same names are replaced; other parameters are kept.
func BuildLink(rawURL string, utm map[string]string, provider, campaignUTM string) (string, error) {
	if rawURL == "" {
		return "", nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("compose: invalid link %q", rawURL)
	}
	vals := map[string]string{}
	for _, k := range UTMKeys {
		if v := strings.TrimSpace(utm[k]); v != "" {
			vals[k] = strings.ReplaceAll(v, "{provider}", provider)
		}
	}
	if len(vals) == 0 && campaignUTM == "" {
		return rawURL, nil
	}
	if vals["utm_source"] == "" {
		vals["utm_source"] = provider
	}
	if vals["utm_medium"] == "" {
		vals["utm_medium"] = "social"
	}
	if vals["utm_campaign"] == "" && campaignUTM != "" {
		vals["utm_campaign"] = campaignUTM
	}
	q := linkQuery(u.RawQuery)
	for _, k := range UTMKeys {
		if v, ok := vals[k]; ok {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

var percent = regexp.MustCompile(`%(?:[0-9A-Fa-f]{2})?`)

// linkQuery reads the parameters the way browsers do (and the preview of the web app). url.ParseQuery leaves out what it
// finds odd, a bare semicolon or percent sign, and the link that is sent would lose those parameters.
func linkQuery(raw string) url.Values {
	text := func(s string) string {
		s = percent.ReplaceAllStringFunc(strings.ReplaceAll(s, "+", " "), func(m string) string {
			if m == "%" {
				return "%25"
			}
			return m
		})
		if out, err := url.PathUnescape(s); err == nil {
			return out
		}
		return s
	}
	q := url.Values{}
	for pair := range strings.SplitSeq(raw, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		q.Add(text(key), text(value))
	}
	return q
}

// Severity of an issue.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Issue is one validation finding; errors block submit/schedule, warnings are shown in the composer.
type Issue struct {
	SocialAccountID *uuid.UUID `json:"social_account_id,omitempty"`
	Provider        string     `json:"provider,omitempty"`
	Severity        string     `json:"severity"`
	Code            string     `json:"code"`
	Capability      string     `json:"capability,omitempty"`
	// Params fill the text the client shows for Code (issueCodes, or capabilityReasons for capability issues);
	// Message is English.
	Params  map[string]any `json:"params,omitempty"`
	Message string         `json:"message"`
}

// Rendered is the final text of one target.
type Rendered struct {
	SocialAccountID uuid.UUID `json:"social_account_id"`
	AccountName     string    `json:"account_name,omitempty"`
	Provider        string    `json:"provider"`
	Format          string    `json:"content_format"`
	Caption         string    `json:"caption"`       // what is sent as the post text (link appended for providers without a link field)
	FirstComment    string    `json:"first_comment"` // after overrides
	LinkURL         string    `json:"link_url"`      // link with UTM parameters, or the one the account has of its own
	CharCount       int       `json:"char_count"`
	CharLimit       int       `json:"char_limit"`
	CountMethod     string    `json:"count_method"`
	HashtagCount    int       `json:"hashtag_count"`
	MediaIDs        []string  `json:"media_ids"`
	Issues          []Issue   `json:"issues"`
	// Options are the platform settings the adapter reads for this post, with its defaults.
	Options map[string]any `json:"options"`
}

// setting is how an adapter reads one option (nil: the platform is told nothing) and the capabilities it reads it for
// (none given: every one).
type setting struct {
	read func(options map[string]any, name string) any
	only string
}

// The readers convert like the adapters do: made_for_kids: 1 is no boolean for them and goes out as false.
func text(o map[string]any, k string) any {
	if v := adapterkit.OptString(o, k); v != "" {
		return v
	}
	return nil
}

func upper(o map[string]any, k string) any {
	if v := adapterkit.OptString(o, k); v != "" {
		return strings.ToUpper(v)
	}
	return nil
}

// flag always reaches the platform, as false when it cannot be read.
func flag(o map[string]any, k string) any {
	v, _ := adapterkit.OptBool(o, k)
	return v
}

// choice reaches the platform only when it can be read.
func choice(o map[string]any, k string) any {
	if v, ok := adapterkit.OptBool(o, k); ok {
		return v
	}
	return nil
}

func moment(o map[string]any, k string) any {
	if at, ok := adapterkit.OptTime(o, k); ok {
		return at.Format(time.RFC3339)
	}
	return nil
}

func list(o map[string]any, k string) any {
	if v := adapterkit.OptStrings(o, k); len(v) > 0 {
		return v
	}
	return nil
}

func upToThree(o map[string]any, k string) any {
	if v := adapterkit.OptStrings(o, k); len(v) > 0 {
		return v[:min(len(v), 3)]
	}
	return nil
}

const anyVideo, anyPhoto = "video reels_short", "image carousel"

// adapterSettings names the settings each adapter reads. Anything else a target carries never reaches the platform, so
// nobody may be told that it does: a post with a time for later goes out at once where the adapter passes over the time.
// The test compares the names and the kinds with the adapters.
var adapterSettings = map[string]map[string]setting{
	social.Facebook:  {"scheduled_publish_time": {moment, "text carousel reels_short"}, "title": {text, "video"}},
	social.Instagram: {"share_to_feed": {choice, anyVideo}, "cover_url": {text, anyVideo}},
	social.BufferIG:  {"share_to_feed": {choice, anyVideo}},
	social.Threads:   {"topic_tag": {text, ""}, "reply_control": {text, ""}},
	social.X:         {},
	social.TikTok: {"privacy_level": {text, ""}, "allow_comment": {flag, ""}, "brand_content": {flag, ""}, "brand_organic": {flag, ""},
		"title": {text, anyPhoto}, "allow_duet": {flag, anyVideo}, "allow_stitch": {flag, anyVideo}},
	social.YouTube: {"title": {text, ""}, "privacy_level": {text, ""}, "scheduled_publish_time": {moment, ""}, "made_for_kids": {flag, ""},
		"synthetic_media": {flag, ""}, "paid_promotion": {flag, ""}, "tags": {list, ""}, "category_id": {text, ""}},
	social.LinkedIn:       {"title": {text, "video"}},
	social.Pinterest:      {"board_id": {text, ""}, "title": {text, ""}, "cover_image_url": {text, anyVideo}},
	social.LineOA:         {"notification_disabled": {flag, ""}, "preview_image_url": {text, "image video carousel"}},
	social.GoogleBusiness: {"language_code": {text, ""}, "cta_type": {upper, ""}, "cta_url": {text, ""}, "scheduled_publish_time": {moment, ""}},
	social.Bluesky:        {"langs": {upToThree, ""}},
	social.Mastodon:       {"visibility": {text, ""}, "language": {text, ""}, "spoiler_text": {text, ""}, "sensitive": {choice, ""}},
	social.Mock:           {"mock": {text, ""}},
}

// titleLength is how much of the first line becomes the title where the platform wants one and none was given.
var titleLength = map[string]int{social.YouTube: 100, social.Pinterest: 100, social.LinkedIn: 100, social.TikTok: 45}

// sentOptions returns the settings of a target the way its adapter reads them, with the title and the visibility the
// adapter chooses by itself.
func sentOptions(t Target, caption, capability string) map[string]any {
	out := map[string]any{}
	reads := func(name string) bool {
		s, ok := adapterSettings[t.Provider][name]
		return ok && (s.only == "" || slices.Contains(strings.Fields(s.only), capability))
	}
	for name := range t.Options {
		if reads(name) {
			if v := adapterSettings[t.Provider][name].read(t.Options, name); v != nil {
				out[name] = v
			}
		}
	}
	if n := titleLength[t.Provider]; n > 0 && reads("title") && out["title"] == nil {
		if title := adapterkit.Title(caption, n); title != "" {
			out["title"] = title
		}
	}
	switch {
	case t.Provider == social.YouTube && (out["privacy_level"] == nil || out["scheduled_publish_time"] != nil):
		out["privacy_level"] = "private" // with a time, YouTube makes it public then
	case t.Provider == social.TikTok && !t.Flags[tiktok.FlagAudited]:
		out["privacy_level"] = tiktok.SelfOnly // whatever was chosen, until TikTok has reviewed the app
	}
	return out
}

// MediaFor returns the media of a target: target-specific media when any exist, otherwise the shared media.
func (c Content) MediaFor(accountID uuid.UUID) []Media {
	var own, shared []Media
	for _, m := range c.Media {
		switch {
		case m.TargetAccountID == nil:
			shared = append(shared, m)
		case *m.TargetAccountID == accountID:
			own = append(own, m)
		}
	}
	out := shared
	if len(own) > 0 {
		out = own
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

var hashtagRe = regexp.MustCompile(`#[\p{L}\p{M}\p{N}_]+`)

// plainTag is a tag hashtagRe reads as one word.
var plainTag = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_]+$`)

// writtenWhole tells whether the text already carries a tag that hashtagRe cuts short, such as COVID-19 or v1.0: "#" and
// the tag, not continued by another character of a word, with or without "-" or "." before it. Both are lower case.
func writtenWhole(text, tag string) bool {
	return !plainTag.MatchString(tag) &&
		regexp.MustCompile(`#`+regexp.QuoteMeta(tag)+`(?:$|[^\p{L}\p{M}\p{N}_.-]|[.-](?:$|[^\p{L}\p{M}\p{N}_]))`).MatchString(text)
}

// linkInline lists providers whose API has no separate link field: the link is appended to the text.
var linkInline = map[string]bool{social.X: true, social.Threads: true, social.Bluesky: true, social.Mastodon: true, social.LineOA: true, social.LinkedIn: true,
	social.YouTube: true, social.Mock: true}

// RenderTarget builds the final caption/first comment/link for one target. The preview shows it and the publishing engine
// sends it, so what was approved is what goes out.
func RenderTarget(c Content, t Target, campaignUTM string) Rendered {
	r := Rendered{SocialAccountID: t.SocialAccountID, AccountName: t.AccountName, Provider: t.Provider, Format: t.Format, Issues: []Issue{}, MediaIDs: []string{}}
	caption, first := c.Caption, c.FirstComment
	if o, ok := c.Overrides[t.Provider]; ok {
		if o.Caption != nil {
			caption = *o.Caption
		}
		if o.FirstComment != nil {
			first = *o.FirstComment
		}
	}
	if t.Caption != nil {
		caption = *t.Caption
	}
	if t.FirstComment != nil {
		first = *t.FirstComment
	}
	caption, first = NormalizeText(caption), NormalizeText(first)
	present := map[string]bool{}
	for _, h := range hashtagRe.FindAllString(caption, -1) {
		present[strings.ToLower(strings.TrimPrefix(h, "#"))] = true
	}
	var add []string
	for _, h := range NormalizeHashtags(c.Hashtags) {
		if !present[strings.ToLower(h)] && !writtenWhole(strings.ToLower(caption), strings.ToLower(h)) {
			add = append(add, "#"+h)
		}
	}
	if len(add) > 0 {
		if caption != "" {
			caption += "\n\n"
		}
		caption += strings.Join(add, " ")
	}
	if link, err := BuildLink(c.LinkURL, c.UTM, social.Network(t.Provider), campaignUTM); err == nil {
		r.LinkURL = link
	}
	if t.Provider == social.GoogleBusiness {
		// The button of the post has a link of its own, and one that calls has none.
		if own := adapterkit.OptString(t.Options, "cta_url"); own != "" {
			r.LinkURL = own
		}
		if strings.EqualFold(adapterkit.OptString(t.Options, "cta_type"), "CALL") {
			r.LinkURL = ""
		}
	}
	if r.LinkURL != "" && linkInline[social.Network(t.Provider)] {
		if strings.Contains(caption, c.LinkURL) {
			r.LinkURL = c.LinkURL // written in the text already: it is not added a second time
		} else {
			if caption != "" {
				caption += "\n"
			}
			caption += r.LinkURL
		}
	}
	r.Caption, r.FirstComment = caption, first
	r.HashtagCount = len(hashtagRe.FindAllString(caption, -1))
	lim := limitFor(t.Provider, t.Format)
	r.CharLimit, r.CountMethod = lim.max, lim.method
	r.CharCount = lim.count(caption)
	var kinds []string
	for _, m := range c.MediaFor(t.SocialAccountID) {
		r.MediaIDs, kinds = append(r.MediaIDs, m.AssetID.String()), append(kinds, m.Kind)
	}
	r.Options = sentOptions(t, caption, social.FormatCapability(t.Format, kinds))
	return r
}

type charLimit struct {
	max    int
	method string
	count  func(string) int
}

func runes(s string) int { return utf8.RuneCountInString(s) }

func utf16Units(s string) int { return len(utf16.Encode([]rune(s))) }

func bufferInstagramUnits(s string) int { return utf16Units(s) + strings.Count(s, "\n") }

// Graphemes approximates user-perceived characters: combining marks (Thai vowels and tone marks above/below,
// variation selectors, ZWJ sequences) do not count separately.
func Graphemes(s string) int {
	n := 0
	prevZWJ := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0x1F3FB && r <= 0x1F3FF):
		case r == 0x200D:
			prevZWJ = true
			continue
		case prevZWJ:
		default:
			n++
		}
		prevZWJ = false
	}
	return n
}

var urlRe = regexp.MustCompile(`https?://[^\s]+`)

// XWeighted counts like twitter-text v3: code points up to U+10FF (Latin, Thai ...) and some punctuation weigh 1,
// everything else (CJK, emoji) 2; every URL counts as 23.
func XWeighted(s string) int {
	n := 0
	rest := urlRe.ReplaceAllStringFunc(s, func(string) string { n += 23; return "" })
	for _, r := range rest {
		switch {
		case r <= 0x10FF, r >= 0x2000 && r <= 0x200D, r >= 0x2010 && r <= 0x201F, r >= 0x2032 && r <= 0x2037:
			n++
		default:
			n += 2
		}
	}
	return n
}

// ThreadsCount counts characters with emoji weighted by their UTF-8 length (Threads API docs).
func ThreadsCount(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x1F000 || (r >= 0x2600 && r <= 0x27BF) {
			n += utf8.RuneLen(r)
		} else {
			n++
		}
	}
	return n
}

// MastodonCount counts characters with every URL as 23.
func MastodonCount(s string) int {
	n := 0
	rest := urlRe.ReplaceAllStringFunc(s, func(string) string { n += 23; return "" })
	return n + runes(rest)
}

// Limits from docs/SOCIAL_API_MATRIX.md and docs/research (facebook: Graph API post limit).
func limitFor(provider, format string) charLimit {
	switch provider {
	case social.Facebook:
		return charLimit{63206, "characters", runes}
	case social.Instagram:
		return charLimit{2200, "characters", runes}
	case social.BufferIG: // Buffer counts an Instagram caption its own way, and refuses by that count
		return charLimit{2200, "utf16 (line break = 2)", bufferInstagramUnits}
	case social.Threads:
		return charLimit{500, "characters (emoji = UTF-8 bytes)", ThreadsCount}
	case social.X:
		return charLimit{280, "x_weighted (URL = 23)", XWeighted}
	case social.TikTok:
		if format == social.FormatFeed || format == social.FormatCarousel {
			return charLimit{4000, "utf16", utf16Units} // photo description
		}
		return charLimit{2200, "utf16", utf16Units}
	case social.YouTube:
		return charLimit{5000, "characters", runes}
	case social.LinkedIn:
		return charLimit{3000, "characters", runes}
	case social.Pinterest:
		return charLimit{800, "characters", runes}
	case social.LineOA:
		return charLimit{5000, "utf16", utf16Units}
	case social.GoogleBusiness:
		return charLimit{1500, "characters", runes}
	case social.Bluesky:
		return charLimit{300, "graphemes", Graphemes}
	case social.Mastodon:
		return charLimit{500, "characters (URL = 23)", MastodonCount}
	}
	return charLimit{5000, "characters", runes}
}

// mediaLimits: max items per post (carousel/multi-image) and minimum for a carousel.
var mediaLimits = map[string]struct{ max, carouselMin, maxVideos int }{
	social.Facebook: {10, 2, 1}, social.Instagram: {10, 2, 1}, social.Threads: {20, 2, 1}, social.X: {4, 2, 1}, social.TikTok: {35, 2, 1},
	social.YouTube: {1, 0, 1}, social.LinkedIn: {20, 2, 1}, social.Pinterest: {5, 2, 1}, social.LineOA: {5, 2, 1}, social.GoogleBusiness: {1, 0, 1},
	social.Bluesky: {4, 2, 1}, social.Mastodon: {4, 2, 1}, social.Mock: {35, 2, 35},
}

var maxHashtags = map[string]int{social.Instagram: 30, social.TikTok: 100}

// Check validates content for every target. strict adds the rules that only matter when the post is about to be
// reviewed or published (media must be processed, at least one target, account must be connected).
func Check(c Content, campaignUTM string, strict bool) ([]Rendered, []Issue) {
	m, mErr := social.Load()
	var all []Issue
	add := func(r *Rendered, sev, code, capKey string, params map[string]any) {
		id := r.SocialAccountID
		is := newIssue(sev, code, capKey, params)
		is.SocialAccountID, is.Provider = &id, r.Provider
		r.Issues = append(r.Issues, is)
		all = append(all, is)
	}
	if strict && len(c.Targets) == 0 {
		all = append(all, newIssue(SeverityError, "no_targets", "", nil))
	}
	if c.ExpiresAt != nil && strict && !c.ExpiresAt.After(time.Now()) {
		all = append(all, newIssue(SeverityError, "content_expired", "", nil))
	}
	out := make([]Rendered, 0, len(c.Targets))
	for _, t := range c.Targets {
		r := RenderTarget(c, t, campaignUTM)
		media := c.MediaFor(t.SocialAccountID)
		var kinds []string
		videos := 0
		for _, md := range media {
			kinds = append(kinds, md.Kind)
			if md.Kind == "video" {
				videos++
			}
			if strict && md.Status != "ready" {
				add(&r, SeverityError, "media_not_ready", "", map[string]any{"status": md.Status})
			}
			if md.Unconverted != "" {
				add(&r, SeverityWarning, "video_not_converted", "", map[string]any{"reason": md.Unconverted})
			}
		}
		if t.Provider != social.Mock && mErr == nil {
			capKey := social.CapabilityKey(t.Provider, t.Format)
			need := social.FormatCapability(t.Format, kinds)
			checkCap(m, &r, add, capKey, need)
			if r.FirstComment != "" {
				checkCap(m, &r, add, capKey, "first_comment")
			}
		}
		if (t.Format == social.FormatReel || t.Format == social.FormatShort) && (videos != 1 || len(media) != 1) {
			add(&r, SeverityError, "video_required", "reels_short", nil)
		}
		if lim, ok := mediaLimits[social.Network(t.Provider)]; ok {
			// A LINE broadcast takes five messages, and the text with its link is one of them.
			if t.Provider == social.LineOA && (r.Caption != "" || r.LinkURL != "") {
				lim.max--
			}
			if len(media) > lim.max {
				add(&r, SeverityError, "too_many_media", "carousel", map[string]any{"max": lim.max, "count": len(media)})
			}
			if t.Format == social.FormatCarousel && len(media) < lim.carouselMin {
				add(&r, SeverityError, "too_few_media", "carousel", map[string]any{"min": lim.carouselMin})
			}
			if videos > lim.maxVideos {
				add(&r, SeverityError, "too_many_videos", "video", map[string]any{"max": lim.maxVideos})
			}
		}
		if r.CharCount > r.CharLimit {
			add(&r, SeverityError, "caption_too_long", "text", map[string]any{"count": r.CharCount, "limit": r.CharLimit, "method": r.CountMethod})
		}
		if mx, ok := maxHashtags[social.Network(t.Provider)]; ok && r.HashtagCount > mx {
			add(&r, SeverityError, "too_many_hashtags", "text", map[string]any{"max": mx, "count": r.HashtagCount})
		}
		later := SeverityWarning // a draft may still lack it
		if strict {
			later = SeverityError
		}
		if t.Provider == social.YouTube {
			// Taken from the first line of the text when none was given, so a video without any text has none.
			if title, _ := r.Options["title"].(string); strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > titleLength[t.Provider] {
				add(&r, later, "video_title_invalid", "", map[string]any{"account": t.AccountName})
			}
		}
		// Pinterest and TikTok photo posts have a title of their own, which their adapters refuse when it is too long.
		if title, _ := r.Options["title"].(string); title != "" {
			length, limit := 0, 0
			switch t.Provider {
			case social.Pinterest:
				length, limit = utf8.RuneCountInString(title), 100
			case social.TikTok:
				length, limit = utf16Units(title), 90
			}
			if length > limit {
				add(&r, later, "caption_too_long", "text", map[string]any{"count": length, "limit": limit, "part": "title"})
			}
		}
		if t.Provider == social.TikTok {
			// TikTok wants a person to choose; there is no value to fall back on.
			if r.Options["privacy_level"] == nil {
				add(&r, later, "privacy_level_required", "", map[string]any{"account": t.AccountName})
			}
			chosen := adapterkit.OptString(t.Options, "privacy_level")
			switch {
			case r.Options["privacy_level"] == tiktok.SelfOnly && r.Options["brand_content"] == true:
				add(&r, later, "branded_content_private", "", map[string]any{"account": t.AccountName})
			case !t.Flags[tiktok.FlagAudited] && chosen != "" && chosen != tiktok.SelfOnly:
				// Shown as private here, the post would go out to everybody once the app counts as reviewed.
				add(&r, later, "privacy_level_unreviewed", "", map[string]any{"account": t.AccountName})
			}
			// commercial_content is the switch above the two kinds of advertising. TikTok has no field for it, but it
			// wants one of the two before the post goes out.
			if on, _ := adapterkit.OptBool(t.Options, "commercial_content"); on && r.Options["brand_content"] != true && r.Options["brand_organic"] != true {
				add(&r, later, "commercial_content_unclear", "", map[string]any{"account": t.AccountName})
			}
		}
		if t.AccountStatus == "needs_reconnect" || t.AccountStatus == "disabled" {
			add(&r, later, "account_needs_reconnect", "", map[string]any{"account": t.AccountName})
		}
		out = append(out, r)
	}
	return out, all
}

// newIssue builds an issue. Its text is issueCodes[code] in the web dictionary, or for a capability the reason of
// that platform capability (capabilityReasons).
func newIssue(sev, code, capKey string, params map[string]any) Issue {
	message := locales.English("issueCodes", code, params)
	if platform, _ := params["platform"].(string); platform != "" {
		if text, ok := locales.Text(locales.Default, "capabilityReasons", platform+"."+capKey, nil, ""); ok {
			message = text
		}
	}
	return Issue{Severity: sev, Code: code, Capability: capKey, Params: params, Message: message}
}

func checkCap(m *social.Matrix, r *Rendered, add func(*Rendered, string, string, string, map[string]any), capKey, need string) {
	cp, ok := m.Capability(capKey, need)
	params := map[string]any{"platform": capKey, "capability": need}
	switch {
	case !ok:
		add(r, SeverityError, "capability_not_supported", need, params)
	case cp.Status == social.Supported:
	case cp.Status == social.Partial:
		add(r, SeverityWarning, "capability_partial", need, params)
	default: // not_supported, unverified
		add(r, SeverityError, "capability_not_supported", need, params)
	}
}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	return slices.ContainsFunc(issues, func(i Issue) bool { return i.Severity == SeverityError })
}

// CampaignUTM is the utm_campaign value of the campaign of a post ("" when it has none).
func CampaignUTM(ctx context.Context, q *store.Queries, p store.Post) string {
	if p.CampaignID == nil {
		return ""
	}
	c, err := q.GetCampaign(ctx, store.GetCampaignParams{WorkspaceID: p.WorkspaceID, ID: *p.CampaignID})
	if err != nil || c.UtmCampaign == nil {
		return ""
	}
	return *c.UtmCampaign
}

// AccountFlags are the capability flags of an account, such as whether TikTok has reviewed the app.
func AccountFlags(a store.SocialAccount) (flags map[string]bool) {
	_ = json.Unmarshal(a.CapabilityFlags, &flags)
	return flags
}

// LoadVersion rebuilds the Content of a stored version (targets with account status, media with asset state).
func LoadVersion(ctx context.Context, q *store.Queries, p store.Post, v store.PostVersion) (Content, error) {
	c := Content{ContentKind: p.ContentKind, CampaignID: p.CampaignID, ExpiresAt: p.ExpiresAt, Caption: v.Caption, FirstComment: v.FirstComment, Hashtags: v.Hashtags}
	if v.LinkUrl != nil {
		c.LinkURL = *v.LinkUrl
	}
	_ = json.Unmarshal(v.Utm, &c.UTM)
	_ = json.Unmarshal(v.PlatformOverrides, &c.Overrides)
	targets, err := q.ListTargetsForVersion(ctx, v.ID)
	if err != nil {
		return c, err
	}
	for _, t := range targets {
		ct := Target{ID: t.ID, SocialAccountID: t.SocialAccountID, Provider: t.Provider, Format: t.ContentFormat, Caption: t.CaptionOverride,
			FirstComment: t.FirstCommentOverride, AccountName: t.AccountName, AccountStatus: "active"}
		_ = json.Unmarshal(t.Options, &ct.Options)
		if acct, err := q.GetSocialAccountByID(ctx, t.SocialAccountID); err == nil {
			ct.AccountStatus, ct.Flags = acct.Status, AccountFlags(acct)
		} else {
			ct.AccountStatus = "disabled"
		}
		c.Targets = append(c.Targets, ct)
	}
	media, err := q.ListPostMedia(ctx, v.ID)
	if err != nil {
		return c, err
	}
	for _, m := range media {
		cm := Media{AssetID: m.MediaAssetID, TargetAccountID: m.TargetSocialAccountID, Position: int(m.Position), AltText: m.AltText, Kind: m.Kind,
			Status: m.AssetStatus, MimeType: m.MimeType, SizeBytes: m.SizeBytes,
			Unconverted: UnconvertedReason(m.AssetMetadata)}
		_ = json.Unmarshal(m.Crop, &cm.Crop)
		if m.Width != nil {
			cm.Width = int(*m.Width)
		}
		if m.Height != nil {
			cm.Height = int(*m.Height)
		}
		if m.DurationMs != nil {
			cm.DurationMs = int(*m.DurationMs)
		}
		c.Media = append(c.Media, cm)
	}
	return c, nil
}

// DefaultFormat is the format a text post takes on a platform.
func DefaultFormat(provider string) string {
	switch social.Network(provider) {
	case social.LineOA:
		return "broadcast"
	case social.Pinterest:
		return "pin"
	}
	return social.FormatFeed
}
