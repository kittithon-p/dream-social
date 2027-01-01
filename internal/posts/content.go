package posts

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

var contentKinds = []string{"feed", "reel", "story", "poster", "carousel", "video", "text"}
var targetFormats = []string{"feed", "reel", "story", "carousel", "video", "short", "text", "pin", "broadcast"}

// TargetInput is one destination in a create/update request.
type TargetInput struct {
	SocialAccountID uuid.UUID      `json:"social_account_id"`
	ContentFormat   string         `json:"content_format"`
	Options         map[string]any `json:"options"`
	Caption         *string        `json:"caption"`
	FirstComment    *string        `json:"first_comment"`
}

// MediaInput is one attachment in a create/update request.
type MediaInput struct {
	MediaAssetID          uuid.UUID      `json:"media_asset_id"`
	AltText               string         `json:"alt_text"`
	TargetSocialAccountID *uuid.UUID     `json:"target_social_account_id"`
	Position              *int           `json:"position"`
	Crop                  map[string]any `json:"crop"`
}

// contentRequest is shared by create (POST /posts), update (PATCH, absent = unchanged) and preview.
type contentRequest struct {
	BrandID           uuid.UUID                    `json:"brand_id"`
	Title             *string                      `json:"title"`
	ContentKind       *string                      `json:"content_kind"`
	Caption           *string                      `json:"caption"`
	FirstComment      *string                      `json:"first_comment"`
	LinkURL           opt[string]                  `json:"link_url"`
	UTM               *map[string]string           `json:"utm"`
	Hashtags          *[]string                    `json:"hashtags"`
	PlatformOverrides *map[string]compose.Override `json:"platform_overrides"`
	Targets           *[]TargetInput               `json:"targets"`
	Media             *[]MediaInput                `json:"media"`
	ExpiresAt         opt[time.Time]               `json:"expires_at"`
	CampaignID        opt[uuid.UUID]               `json:"campaign_id"`
	ChangeNote        string                       `json:"change_note"`
	LockVersion       *int32                       `json:"lock_version"`
}

// draftState is the editable state of a post: meta + content.
type draftState struct {
	Title   string
	Content compose.Content
}

// apply merges req into st and validates field shapes (not ownership, which needs the database).
func (req contentRequest) apply(st *draftState) error {
	v := httpx.Validation{}
	c := &st.Content
	if req.Title != nil {
		st.Title = strings.TrimSpace(*req.Title)
	}
	v.Check(utf8.RuneCountInString(st.Title) <= 200, "title", "max 200 characters")
	if req.ContentKind != nil {
		c.ContentKind = *req.ContentKind
	}
	if c.ContentKind == "" {
		c.ContentKind = "feed"
	}
	v.Check(slices.Contains(contentKinds, c.ContentKind), "content_kind", "must be one of "+strings.Join(contentKinds, ", "))
	if req.Caption != nil {
		c.Caption = *req.Caption
	}
	v.Check(utf8.RuneCountInString(c.Caption) <= 70000, "caption", "max 70000 characters")
	if req.FirstComment != nil {
		c.FirstComment = *req.FirstComment
	}
	v.Check(utf8.RuneCountInString(c.FirstComment) <= 10000, "first_comment", "max 10000 characters")
	if req.LinkURL.Set {
		c.LinkURL = ""
		if !req.LinkURL.Null {
			c.LinkURL = strings.TrimSpace(req.LinkURL.V)
		}
	}
	if c.LinkURL != "" {
		u, err := url.Parse(c.LinkURL)
		v.Check(err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && len(c.LinkURL) <= 2048, "link_url",
			"must be an absolute http(s) URL without credentials")
	}
	if req.UTM != nil {
		c.UTM = map[string]string{}
		for k, val := range *req.UTM {
			if !slices.Contains(compose.UTMKeys, k) {
				v.Add("utm", "allowed keys: "+strings.Join(compose.UTMKeys, ", "))
				continue
			}
			val = strings.TrimSpace(val)
			v.Check(utf8.RuneCountInString(val) <= 200, "utm."+k, "max 200 characters")
			if val != "" {
				c.UTM[k] = val
			}
		}
	}
	if req.Hashtags != nil {
		c.Hashtags = compose.NormalizeHashtags(*req.Hashtags)
	}
	v.Check(len(c.Hashtags) <= 60, "hashtags", "at most 60 hashtags")
	for _, h := range c.Hashtags {
		v.Check(utf8.RuneCountInString(h) <= 100, "hashtags", "each hashtag must be at most 100 characters")
	}
	if req.PlatformOverrides != nil {
		c.Overrides = *req.PlatformOverrides
	}
	for k, o := range c.Overrides {
		v.Check(k == social.Mock || slices.Contains(social.AllProviders, k), "platform_overrides", "unknown provider "+k)
		if o.Caption != nil {
			v.Check(utf8.RuneCountInString(*o.Caption) <= 70000, "platform_overrides."+k+".caption", "max 70000 characters")
		}
	}
	if req.ExpiresAt.Set {
		before := c.ExpiresAt
		c.ExpiresAt = nil
		if !req.ExpiresAt.Null {
			// Whole seconds, as the content hash counts them: what changes the end also makes a new version.
			t := req.ExpiresAt.V.UTC()
			// An end saved with fractions stays as it is when the same second comes back.
			if at, had := wholeSecond(&t), wholeSecond(before); had == nil || !at.Equal(*had) {
				before = at
			}
			c.ExpiresAt = before
		}
	}
	if req.CampaignID.Set {
		c.CampaignID = nil
		if !req.CampaignID.Null {
			id := req.CampaignID.V
			c.CampaignID = &id
		}
	}
	if req.Targets != nil {
		c.Targets = nil
		seen := map[uuid.UUID]bool{}
		v.Check(len(*req.Targets) <= 30, "targets", "at most 30 targets")
		for i, t := range *req.Targets {
			f := fmt.Sprintf("targets[%d]", i)
			if seen[t.SocialAccountID] {
				v.Add(f+".social_account_id", "duplicate account")
			}
			seen[t.SocialAccountID] = true
			if t.ContentFormat == "" {
				t.ContentFormat = defaultFormat(c.ContentKind)
			}
			v.Check(slices.Contains(targetFormats, t.ContentFormat), f+".content_format", "must be one of "+strings.Join(targetFormats, ", "))
			if raw, _ := json.Marshal(t.Options); len(raw) > 8192 {
				v.Add(f+".options", "too large")
			}
			c.Targets = append(c.Targets, compose.Target{SocialAccountID: t.SocialAccountID, Format: t.ContentFormat, Options: t.Options, Caption: t.Caption, FirstComment: t.FirstComment})
		}
	}
	if req.Media != nil {
		c.Media = nil
		v.Check(len(*req.Media) <= 35, "media", "at most 35 media items")
		next := map[string]int{}
		for i, m := range *req.Media {
			f := fmt.Sprintf("media[%d]", i)
			key := ""
			if m.TargetSocialAccountID != nil {
				key = m.TargetSocialAccountID.String()
			}
			pos := next[key]
			if m.Position != nil {
				pos = *m.Position
			}
			next[key] = pos + 1
			v.Check(pos >= 0 && pos <= 34, f+".position", "must be 0-34")
			v.Check(utf8.RuneCountInString(m.AltText) <= 1000, f+".alt_text", "max 1000 characters")
			c.Media = append(c.Media, compose.Media{AssetID: m.MediaAssetID, TargetAccountID: m.TargetSocialAccountID, Position: pos, AltText: m.AltText, Crop: m.Crop})
		}
		seenPos := map[string]bool{}
		for i, m := range c.Media {
			k := fmt.Sprintf("%v/%d", m.TargetAccountID, m.Position)
			if seenPos[k] {
				v.Add(fmt.Sprintf("media[%d].position", i), "duplicate position")
			}
			seenPos[k] = true
		}
	}
	for i, m := range c.Media {
		if m.TargetAccountID != nil && !slices.ContainsFunc(c.Targets, func(t compose.Target) bool { return t.SocialAccountID == *m.TargetAccountID }) {
			v.Add(fmt.Sprintf("media[%d].target_social_account_id", i), "must be one of the post's targets")
		}
	}
	v.Check(utf8.RuneCountInString(req.ChangeNote) <= 500, "change_note", "max 500 characters")
	return v.Err()
}

func defaultFormat(kind string) string {
	switch kind {
	case "reel":
		return social.FormatReel
	case "story":
		return social.FormatStory
	case "carousel":
		return social.FormatCarousel
	case "video":
		return social.FormatVideo
	case "text":
		return social.FormatText
	}
	return social.FormatFeed
}

// resolveOwnership fills provider/account data and media data, enforcing that every account, asset and campaign
// belongs to the post's brand (422 otherwise; the composite FKs are the second line of defence).
func resolveOwnership(ctx context.Context, q *store.Queries, wsID, brandID uuid.UUID, c *compose.Content) error {
	v := httpx.Validation{}
	for i := range c.Targets {
		t := &c.Targets[i]
		f := fmt.Sprintf("targets[%d].social_account_id", i)
		acct, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: wsID, ID: t.SocialAccountID})
		switch {
		case db.IsNotFound(err):
			v.Add(f, "social account not found")
			continue
		case err != nil:
			return err
		case acct.BrandID != brandID:
			v.Add(f, "social account belongs to another brand")
			continue
		}
		t.Provider, t.AccountName, t.AccountStatus, t.Flags = acct.Provider, acct.DisplayName, acct.Status, compose.AccountFlags(acct)
		if t.Options == nil {
			t.Options = map[string]any{}
		}
	}
	if len(c.Media) > 0 {
		ids := make([]uuid.UUID, 0, len(c.Media))
		for _, m := range c.Media {
			ids = append(ids, m.AssetID)
		}
		assets, err := q.GetMediaAssetsByIDs(ctx, store.GetMediaAssetsByIDsParams{WorkspaceID: wsID, BrandID: brandID, Ids: ids})
		if err != nil {
			return err
		}
		byID := map[uuid.UUID]store.MediaAsset{}
		for _, a := range assets {
			byID[a.ID] = a
		}
		for i := range c.Media {
			m := &c.Media[i]
			a, ok := byID[m.AssetID]
			f := fmt.Sprintf("media[%d].media_asset_id", i)
			switch {
			case !ok:
				v.Add(f, "media not found in this brand's library")
				continue
			case a.Status == "uploading" || a.Status == "failed" || a.Status == "quarantined":
				v.Add(f, "media is not usable (status "+a.Status+")")
				continue
			}
			m.Kind, m.Status, m.MimeType, m.SizeBytes = a.Kind, a.Status, a.MimeType, a.SizeBytes
			m.Unconverted = compose.UnconvertedReason(a.Metadata)
			if a.Width != nil {
				m.Width = int(*a.Width)
			}
			if a.Height != nil {
				m.Height = int(*a.Height)
			}
			if a.DurationMs != nil {
				m.DurationMs = int(*a.DurationMs)
			}
			if m.AltText == "" {
				m.AltText = a.AltText
			}
			if m.Crop == nil {
				m.Crop = map[string]any{}
			}
		}
	}
	if c.CampaignID != nil {
		camp, err := q.GetCampaign(ctx, store.GetCampaignParams{WorkspaceID: wsID, ID: *c.CampaignID})
		if err != nil || camp.BrandID != brandID {
			v.Add("campaign_id", "campaign not found in this brand")
		}
	}
	return v.Err()
}

// resolveSaved is resolveOwnership for pictures that were saved before: they keep the description they were saved with. A
// text the library got since would count as an edit, and would go out without anybody having seen it.
func resolveSaved(ctx context.Context, q *store.Queries, wsID, brandID uuid.UUID, c *compose.Content) error {
	saved := slices.Clone(c.Media)
	if err := resolveOwnership(ctx, q, wsID, brandID, c); err != nil {
		return err
	}
	for i, m := range saved {
		c.Media[i].AltText = m.AltText
	}
	return nil
}

// actorFields returns the created_by_* columns for the request principal.
func actorFields(ctx context.Context) (typ string, userID, keyID *uuid.UUID) {
	p := identity.PrincipalFrom(ctx)
	switch {
	case p == nil:
		return "system", nil, nil
	case p.IsMCP():
		u := p.UserID
		return "mcp_oauth", &u, nil
	case p.IsAPIKey():
		u, k := p.UserID, p.APIKeyID
		return "api_key", &u, &k
	}
	u := p.UserID
	return "user", &u, nil
}

// createVersion stores an immutable version with its targets and media and makes it current.
func createVersion(ctx context.Context, q *store.Queries, post store.Post, c compose.Content, note string) (store.PostVersion, error) {
	typ, uid, kid := actorFields(ctx)
	return createVersionAs(ctx, q, post, c, compose.CampaignUTM(ctx, q, post), note, typ, uid, kid)
}

// campaignUTM is what the campaign adds to the link; it stays with the version, whatever happens to the campaign later.
func createVersionAs(ctx context.Context, q *store.Queries, post store.Post, c compose.Content, campaignUTM, note, typ string, uid, kid *uuid.UUID) (store.PostVersion, error) {
	n := c.Normalize()
	no, err := q.NextVersionNo(ctx, post.ID)
	if err != nil {
		return store.PostVersion{}, err
	}
	utm, _ := json.Marshal(n.UTM)
	ovr, _ := json.Marshal(n.Overrides)
	var link *string
	if n.LinkURL != "" {
		link = &n.LinkURL
	}
	if kid != nil {
		uid = nil
	}
	v, err := q.CreatePostVersion(ctx, store.CreatePostVersionParams{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, VersionNo: no, Caption: n.Caption,
		FirstComment: n.FirstComment, LinkUrl: link, Utm: utm, CampaignUtm: campaignUTM, Hashtags: n.Hashtags, PlatformOverrides: ovr, ContentHash: c.Hash(), ChangeNote: strings.TrimSpace(note),
		CreatedByType: typ, CreatedByUserID: uid, CreatedByApiKeyID: kid})
	if err != nil {
		return v, err
	}
	for _, t := range n.Targets {
		opts, _ := json.Marshal(t.Options)
		if _, err := q.CreatePostTarget(ctx, store.CreatePostTargetParams{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, PostVersionID: v.ID,
			SocialAccountID: t.SocialAccountID, Provider: t.Provider, ContentFormat: t.Format, CaptionOverride: t.Caption, FirstCommentOverride: t.FirstComment,
			Options: opts, Status: "DRAFT"}); err != nil {
			return v, mapFK(err, "targets")
		}
	}
	for _, m := range n.Media {
		crop, _ := json.Marshal(m.Crop)
		if err := q.AddPostMedia(ctx, store.AddPostMediaParams{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostVersionID: v.ID, MediaAssetID: m.AssetID,
			TargetSocialAccountID: m.TargetAccountID, Position: int16(m.Position), AltText: m.AltText, Crop: crop}); err != nil { //nolint:gosec // G115: 0-34 validated
			return v, mapFK(err, "media")
		}
	}
	vid := v.ID
	return v, q.SetPostCurrentVersion(ctx, store.SetPostCurrentVersionParams{VersionID: &vid, ID: post.ID})
}

// mapFK converts composite-FK violations (cross-brand references that slipped past the checks) into 422.
func mapFK(err error, field string) error {
	if db.IsForeignKeyViolation(err) {
		return httpx.Validation{field: "references a resource of another brand"}.Err()
	}
	if db.IsUniqueViolation(err, "") {
		return httpx.Validation{field: "duplicate entry"}.Err()
	}
	return err
}

// --- DTOs -------------------------------------------------------------------------------------------------------

// PostDTO is the list view of a post.
type PostDTO struct {
	ID           uuid.UUID  `json:"id"`
	BrandID      uuid.UUID  `json:"brand_id"`
	CampaignID   *uuid.UUID `json:"campaign_id"`
	Title        string     `json:"title"`
	ContentKind  string     `json:"content_kind"`
	Status       string     `json:"status"`
	StatusReason *string    `json:"status_reason"`
	// StatusReasonCode and its params name the reason the client shows in its language; status_reason is the fallback.
	StatusReasonCode   *string         `json:"status_reason_code"`
	StatusReasonParams json.RawMessage `json:"status_reason_params,omitempty"`
	StatusChangedAt    time.Time       `json:"status_changed_at"`
	CurrentVersionID   *uuid.UUID      `json:"current_version_id"`
	ApprovedVersionID  *uuid.UUID      `json:"approved_version_id"`
	ExpiresAt          *time.Time      `json:"expires_at"`
	Source             string          `json:"source"`
	DuplicatedFrom     *uuid.UUID      `json:"duplicated_from"`
	CreatedByType      string          `json:"created_by_type"`
	CreatedByUserID    *uuid.UUID      `json:"created_by_user_id"`
	FirstPublishedAt   *time.Time      `json:"first_published_at"`
	LockVersion        int32           `json:"lock_version"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

// PostListItem is a post as a list shows it.
type PostListItem struct {
	PostDTO
	// SeriesID is set on the posts of a recurring post and on the post it repeats.
	SeriesID *uuid.UUID `json:"series_id"`
	// CaptionExcerpt is the start of the current caption, for posts without a title.
	CaptionExcerpt string   `json:"caption_excerpt"`
	Providers      []string `json:"providers"`
}

func toPostDTO(p store.Post) PostDTO {
	return PostDTO{ID: p.ID, BrandID: p.BrandID, CampaignID: p.CampaignID, Title: p.Title, ContentKind: p.ContentKind, Status: p.Status, StatusReason: p.StatusReason, StatusReasonCode: p.StatusReasonCode, StatusReasonParams: p.StatusReasonParams,
		StatusChangedAt: p.StatusChangedAt, CurrentVersionID: p.CurrentVersionID, ApprovedVersionID: p.ApprovedVersionID, ExpiresAt: p.ExpiresAt, Source: p.Source,
		DuplicatedFrom: p.DuplicatedFrom, CreatedByType: p.CreatedByType, CreatedByUserID: p.CreatedByUserID, FirstPublishedAt: p.FirstPublishedAt,
		LockVersion: p.LockVersion, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

// VersionDTO is one immutable version.
type VersionDTO struct {
	ID                uuid.UUID                   `json:"id"`
	VersionNo         int32                       `json:"version_no"`
	Caption           string                      `json:"caption"`
	FirstComment      string                      `json:"first_comment"`
	LinkURL           *string                     `json:"link_url"`
	UTM               map[string]string           `json:"utm"`
	CampaignUTM       string                      `json:"campaign_utm"` // of the campaign when this version was written
	Hashtags          []string                    `json:"hashtags"`
	PlatformOverrides map[string]compose.Override `json:"platform_overrides"`
	ContentHash       string                      `json:"content_hash"`
	ChangeNote        string                      `json:"change_note"`
	CreatedByType     string                      `json:"created_by_type"`
	CreatedByUserID   *uuid.UUID                  `json:"created_by_user_id"`
	CreatedAt         time.Time                   `json:"created_at"`
	Targets           []TargetDTO                 `json:"targets,omitempty"`
	Media             []MediaDTO                  `json:"media,omitempty"`
}

func toVersionDTO(v store.PostVersion) VersionDTO {
	d := VersionDTO{ID: v.ID, CampaignUTM: v.CampaignUtm, VersionNo: v.VersionNo, Caption: v.Caption, FirstComment: v.FirstComment, LinkURL: v.LinkUrl, Hashtags: v.Hashtags,
		ContentHash: hex.EncodeToString(v.ContentHash), ChangeNote: v.ChangeNote, CreatedByType: v.CreatedByType, CreatedByUserID: v.CreatedByUserID, CreatedAt: v.CreatedAt,
		UTM: map[string]string{}, PlatformOverrides: map[string]compose.Override{}}
	_ = json.Unmarshal(v.Utm, &d.UTM)
	_ = json.Unmarshal(v.PlatformOverrides, &d.PlatformOverrides)
	if d.Hashtags == nil {
		d.Hashtags = []string{}
	}
	return d
}

// TargetDTO is a destination with its own publishing status.
type TargetDTO struct {
	ID                 uuid.UUID       `json:"id"`
	PostVersionID      uuid.UUID       `json:"post_version_id"`
	SocialAccountID    uuid.UUID       `json:"social_account_id"`
	AccountName        string          `json:"account_name"`
	AccountUsername    *string         `json:"account_username"`
	PublishMode        string          `json:"publish_mode"`
	Provider           string          `json:"provider"`
	ContentFormat      string          `json:"content_format"`
	Caption            *string         `json:"caption"`
	FirstComment       *string         `json:"first_comment"`
	Options            json.RawMessage `json:"options"`
	Status             string          `json:"status"`
	StatusReason       *string         `json:"status_reason"`
	StatusReasonCode   *string         `json:"status_reason_code"`
	StatusReasonParams json.RawMessage `json:"status_reason_params,omitempty"`
	ScheduledAt        *time.Time      `json:"scheduled_at"`
	ExternalPostID     *string         `json:"external_post_id"`
	ExternalURL        *string         `json:"external_url"`
	PublishedAt        *time.Time      `json:"published_at"`
	AttemptCount       int32           `json:"attempt_count"`
	// RemovedAt is set once a published destination was deleted on its platform; CanDelete says whether that is possible.
	RemovedAt *time.Time `json:"removed_at,omitempty"`
	CanDelete bool       `json:"can_delete"`
	// RemovedByHand: a person recorded that it was deleted on the platform itself.
	RemovedByHand bool `json:"removed_by_hand,omitempty"`
	// DeleteFirstComment says what deleting would do with our first comment: with_post, stays, unknown, or "" for none.
	DeleteFirstComment string      `json:"delete_first_comment,omitempty"`
	LastErrorCode      *string     `json:"last_error_code"`
	LastErrorMessage   *string     `json:"last_error_message"`
	LastAttempt        *AttemptDTO `json:"last_attempt,omitempty"`
}

// AttemptDTO summarizes the latest provider call of a target.
type AttemptDTO struct {
	AttemptNo    int32      `json:"attempt_no"`
	Outcome      string     `json:"outcome"`
	HTTPStatus   *int32     `json:"http_status"`
	ErrorCode    *string    `json:"error_code"`
	ErrorMessage *string    `json:"error_message"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

// MediaDTO is an attachment of a version.
type MediaDTO struct {
	MediaAssetID          uuid.UUID       `json:"media_asset_id"`
	TargetSocialAccountID *uuid.UUID      `json:"target_social_account_id"`
	Position              int16           `json:"position"`
	AltText               string          `json:"alt_text"`
	Crop                  json.RawMessage `json:"crop"`
	Kind                  string          `json:"kind"`
	MimeType              string          `json:"mime_type"`
	Status                string          `json:"status"`
	Width                 *int32          `json:"width"`
	Height                *int32          `json:"height"`
	DurationMs            *int32          `json:"duration_ms"`
	URL                   *string         `json:"url,omitempty"`
}

func (s *Service) versionDetail(ctx context.Context, q *store.Queries, v store.PostVersion, withAttempts bool) (VersionDTO, error) {
	d := toVersionDTO(v)
	targets, err := q.ListTargetsForVersion(ctx, v.ID)
	if err != nil {
		return d, err
	}
	d.Targets = make([]TargetDTO, 0, len(targets))
	for _, t := range targets {
		td := TargetDTO{ID: t.ID, PostVersionID: t.PostVersionID, SocialAccountID: t.SocialAccountID, AccountName: t.AccountName, AccountUsername: t.AccountUsername,
			PublishMode: t.AccountPublishMode, Provider: t.Provider, ContentFormat: t.ContentFormat, Caption: t.CaptionOverride, FirstComment: t.FirstCommentOverride,
			Options: t.Options, Status: t.Status, StatusReason: t.StatusReason, StatusReasonCode: t.StatusReasonCode, StatusReasonParams: t.StatusReasonParams, ScheduledAt: t.ScheduledAt, ExternalPostID: t.ExternalPostID, ExternalURL: t.ExternalUrl,
			PublishedAt: t.PublishedAt, AttemptCount: t.AttemptCount, LastErrorCode: t.LastErrorCode, LastErrorMessage: t.LastErrorMessage,
			RemovedAt: t.RemovedAt, RemovedByHand: t.RemovedByHand, CanDelete: t.Status == "PUBLISHED" && t.RemovedAt == nil && t.ExternalPostID != nil && s.Engine != nil && s.Engine.CanDelete(t.Provider)}
		if td.CanDelete {
			if td.DeleteFirstComment, err = s.Engine.FirstCommentPlan(ctx, q, t.Provider, t.ID); err != nil {
				return d, err
			}
		}
		if withAttempts && t.AttemptCount > 0 {
			if atts, err := q.ListAttemptsForTarget(ctx, t.ID); err == nil && len(atts) > 0 {
				a := atts[0]
				td.LastAttempt = &AttemptDTO{AttemptNo: a.AttemptNo, Outcome: a.Outcome, HTTPStatus: a.HttpStatus, ErrorCode: a.ErrorCode, ErrorMessage: a.ErrorMessage,
					StartedAt: a.StartedAt, FinishedAt: a.FinishedAt}
			}
		}
		d.Targets = append(d.Targets, td)
	}
	media, err := q.ListPostMedia(ctx, v.ID)
	if err != nil {
		return d, err
	}
	d.Media = make([]MediaDTO, 0, len(media))
	for _, m := range media {
		md := MediaDTO{MediaAssetID: m.MediaAssetID, TargetSocialAccountID: m.TargetSocialAccountID, Position: m.Position, AltText: m.AltText, Crop: m.Crop, Kind: m.Kind,
			MimeType: m.MimeType, Status: m.AssetStatus, Width: m.Width, Height: m.Height, DurationMs: m.DurationMs}
		if s.Media != nil && m.MetadataCleanedAt != nil && (m.AssetStatus == "ready" || m.AssetStatus == "processing") {
			if u, err := s.Media.SignedURL(ctx, m.StorageKey, 0); err == nil {
				md.URL = &u
			}
		}
		d.Media = append(d.Media, md)
	}
	return d, nil
}

// --- handlers ---------------------------------------------------------------------------------------------------

func loadBrand(ctx context.Context, q *store.Queries, id uuid.UUID) (store.Brand, error) {
	a := identity.AccessFrom(ctx)
	if !a.CanAccessBrand(id) {
		return store.Brand{}, httpx.NotFound("brand not found")
	}
	b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: id})
	if db.IsNotFound(err) {
		return b, httpx.NotFound("brand not found")
	}
	return b, err
}

// CreateResponse / UpdateResponse carry the post, its current version and composer warnings.
type CreateResponse struct {
	Post    PostDTO         `json:"post"`
	Version VersionDTO      `json:"version"`
	Issues  []compose.Issue `json:"issues"`
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var req contentRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	st := draftState{}
	if err := req.apply(&st); err != nil {
		return err
	}
	var out CreateResponse
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		b, err := loadBrand(ctx, q, req.BrandID)
		if err != nil {
			return err
		}
		if err := errIfArchived(b); err != nil {
			return err
		}
		if err := resolveOwnership(ctx, q, a.WorkspaceID, b.ID, &st.Content); err != nil {
			return err
		}
		typ, uid, kid := actorFields(ctx)
		source := "manual"
		switch typ {
		case "api_key":
			source = "api"
		case "mcp_oauth":
			source = "mcp"
		}
		post, err := q.CreatePost(ctx, store.CreatePostParams{WorkspaceID: a.WorkspaceID, BrandID: b.ID, CampaignID: st.Content.CampaignID, Title: st.Title,
			ContentKind: st.Content.ContentKind, ExpiresAt: st.Content.ExpiresAt, Source: source, CreatedByType: typ, CreatedByUserID: uid, CreatedByApiKeyID: kid})
		if err != nil {
			return mapFK(err, "campaign_id")
		}
		v, err := createVersion(ctx, q, post, st.Content, req.ChangeNote)
		if err != nil {
			return err
		}
		post, err = q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: post.ID})
		if err != nil {
			return err
		}
		vd, err := s.versionDetail(ctx, q, v, false)
		if err != nil {
			return err
		}
		_, issues := compose.Check(st.Content, v.CampaignUtm, false)
		out = CreateResponse{Post: toPostDTO(post), Version: vd, Issues: nonNil(issues)}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &b.ID, Action: "post.create", TargetType: "post", TargetID: post.ID.String(),
			Metadata: map[string]any{"version_id": v.ID.String(), "targets": len(st.Content.Targets), "media": len(st.Content.Media)}})
	})
	if err != nil {
		return err
	}
	w.Header().Set("ETag", strconv.Quote(strconv.Itoa(int(out.Post.LockVersion))))
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// editable statuses: published or in-flight posts must be duplicated instead.
var editable = []string{"DRAFT", "PENDING_REVIEW", "APPROVED", "REJECTED", "SCHEDULED", "QUEUED", "PAUSED", "FAILED", "CANCELLED", "EXPIRED"}

// needsReapproval lists statuses whose approval is invalidated (and resubmitted) by a content change.
var needsReapproval = []string{"PENDING_REVIEW", "APPROVED", "SCHEDULED", "QUEUED", "PAUSED"}

// UpdateResponse adds what happened to the approval.
type UpdateResponse struct {
	CreateResponse
	NewVersion         bool   `json:"new_version"`
	PreviousStatus     string `json:"previous_status"`
	ApprovalReset      bool   `json:"approval_reset"`
	RequiresReschedule bool   `json:"requires_reschedule"`
}

func lockVersionFrom(r *http.Request, body *int32) (*int32, error) {
	if body != nil {
		return body, nil
	}
	if m := strings.Trim(strings.TrimPrefix(r.Header.Get("If-Match"), "W/"), "\" "); m != "" {
		n, err := strconv.Atoi(m)
		if err != nil {
			return nil, httpx.BadRequest("invalid_if_match", "If-Match must be the post's lock_version ETag")
		}
		v := int32(n) //nolint:gosec // G115: lock versions are small
		return &v, nil
	}
	return nil, nil
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	var req contentRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if req.BrandID != uuid.Nil {
		return httpx.Validation{"brand_id": "a post cannot move to another brand; duplicate it instead"}.Err()
	}
	lock, err := lockVersionFrom(r, req.LockVersion)
	if err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out UpdateResponse
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
		if lock != nil && *lock != post.LockVersion {
			e := codedError(http.StatusConflict, "version_conflict", nil)
			e.Details = map[string]string{"lock_version": strconv.Itoa(int(post.LockVersion))}
			return e
		}
		if !slices.Contains(editable, post.Status) {
			return codedError(http.StatusConflict, "not_editable", map[string]any{"status": post.Status})
		}
		cur, err := q.GetPostVersion(ctx, *post.CurrentVersionID)
		if err != nil {
			return err
		}
		c, err := compose.LoadVersion(ctx, q, post, cur)
		if err != nil {
			return err
		}
		st := draftState{Title: post.Title, Content: c}
		if err := req.apply(&st); err != nil {
			return err
		}
		resolve := resolveOwnership
		if req.Media == nil {
			resolve = resolveSaved
		}
		if err := resolve(ctx, q, a.WorkspaceID, post.BrandID, &st.Content); err != nil {
			return err
		}
		out.PreviousStatus = post.Status
		changed := !equalBytes(st.Content.Hash(), cur.ContentHash)
		if st.Title != post.Title || st.Content.ContentKind != post.ContentKind || !sameTime(st.Content.ExpiresAt, post.ExpiresAt) || !sameID(st.Content.CampaignID, post.CampaignID) {
			if post, err = q.UpdatePostMeta(ctx, store.UpdatePostMetaParams{Title: st.Title, ContentKind: st.Content.ContentKind, CampaignID: st.Content.CampaignID,
				ExpiresAt: st.Content.ExpiresAt, ID: post.ID}); err != nil {
				return mapFK(err, "campaign_id")
			}
		}
		v := cur
		if changed {
			out.NewVersion = true
			// The old version may be scheduled: stop it before the new version replaces it (re-approval required).
			if err := s.Approval.StopVersion(ctx, q, a.WorkspaceID, cur.ID, "content_edited"); err != nil {
				return err
			}
			if _, err := s.Approval.Supersede(ctx, q, post, "new version"); err != nil {
				return err
			}
			if v, err = createVersion(ctx, q, post, st.Content, req.ChangeNote); err != nil {
				return err
			}
			if post, err = q.GetPostForUpdate(ctx, store.GetPostForUpdateParams{WorkspaceID: a.WorkspaceID, ID: post.ID}); err != nil {
				return err
			}
			text, code, raw := locales.Reason("content_edited_version", map[string]any{"version": int(v.VersionNo)})
			if err := q.SetPostStatus(ctx, store.SetPostStatusParams{Status: "DRAFT", StatusReason: text, StatusReasonCode: code, StatusReasonParams: raw, ClearApproval: true, ID: post.ID}); err != nil {
				return err
			}
			if slices.Contains(needsReapproval, out.PreviousStatus) {
				out.ApprovalReset = out.PreviousStatus != "PENDING_REVIEW"
				out.RequiresReschedule = slices.Contains([]string{"SCHEDULED", "QUEUED", "PAUSED"}, out.PreviousStatus)
				// Whoever may publish needs nobody: their edit of an approved post stays a draft to publish or schedule again,
				// unless the policy approves by itself. A post that waited for a reviewer goes on waiting for one.
				var opts []approval.SubmitOption
				if out.ApprovalReset {
					direct, err := approval.MayPublishDirectly(ctx, q, post)
					if err != nil {
						return err
					}
					if direct {
						opts = append(opts, approval.OnlyAutomatic())
					}
				}
				// Resubmit automatically when the new content is valid; otherwise the post stays a draft.
				if _, issues := compose.Check(st.Content, v.CampaignUtm, true); !compose.HasErrors(issues) {
					if _, err := s.Approval.SubmitVersion(ctx, q, post, v, st.Content, approval.ActorFrom(ctx), "auto-resubmitted after edit", opts...); err != nil {
						return err
					}
				}
			}
		}
		if post, err = q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: post.ID}); err != nil {
			return err
		}
		vd, err := s.versionDetail(ctx, q, v, false)
		if err != nil {
			return err
		}
		_, issues := compose.Check(st.Content, v.CampaignUtm, false)
		out.CreateResponse = CreateResponse{Post: toPostDTO(post), Version: vd, Issues: nonNil(issues)}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.update", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"new_version": out.NewVersion, "version_id": v.ID.String(), "previous_status": out.PreviousStatus,
				"status": post.Status}})
	})
	if err != nil {
		return err
	}
	w.Header().Set("ETag", strconv.Quote(strconv.Itoa(int(out.Post.LockVersion))))
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func equalBytes(a, b []byte) bool { return hex.EncodeToString(a) == hex.EncodeToString(b) }

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// DetailDTO is GET /posts/{id}.
type DetailDTO struct {
	Post      PostDTO               `json:"post"`
	Version   VersionDTO            `json:"version"`
	Versions  []VersionDTO          `json:"versions"`
	Approvals []approval.RequestDTO `json:"approvals"`
	Issues    []compose.Issue       `json:"issues"`
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := s.q()
	post, err := approval.LoadPost(r, q, false)
	if err != nil {
		return err
	}
	out := DetailDTO{Post: toPostDTO(post), Versions: []VersionDTO{}, Approvals: []approval.RequestDTO{}, Issues: []compose.Issue{}}
	if post.CurrentVersionID != nil {
		v, err := q.GetPostVersion(ctx, *post.CurrentVersionID)
		if err != nil {
			return err
		}
		if out.Version, err = s.versionDetail(ctx, q, v, true); err != nil {
			return err
		}
		if c, err := compose.LoadVersion(ctx, q, post, v); err == nil {
			_, issues := compose.Check(c, v.CampaignUtm, false)
			out.Issues = nonNil(issues)
		}
	}
	versions, err := q.ListPostVersions(ctx, post.ID)
	if err != nil {
		return err
	}
	for _, v := range versions {
		out.Versions = append(out.Versions, toVersionDTO(v))
	}
	reqs, err := q.ListApprovalsForPost(ctx, post.ID)
	if err != nil {
		return err
	}
	for _, x := range reqs {
		out.Approvals = append(out.Approvals, approval.RequestDTO{ID: x.ID, PostID: x.PostID, BrandID: x.BrandID, PostVersionID: x.PostVersionID,
			ContentHash: hex.EncodeToString(x.ContentHash), Status: x.Status, RiskLevel: x.RiskLevel, LevelsRequired: x.LevelsRequired, LevelsApproved: x.LevelsApproved,
			Policy: x.PolicySnapshot, SubmittedBy: x.SubmittedByType, SubmittedAt: x.SubmittedAt, DecidedAt: x.DecidedAt})
	}
	w.Header().Set("ETag", strconv.Quote(strconv.Itoa(int(post.LockVersion))))
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGetVersion(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := s.q()
	post, err := approval.LoadPost(r, q, false)
	if err != nil {
		return err
	}
	vid, ok := urlUUID(r, "versionID")
	if !ok {
		return httpx.NotFound("version not found")
	}
	v, err := q.GetPostVersion(ctx, vid)
	if db.IsNotFound(err) || (err == nil && v.PostID != post.ID) {
		return httpx.NotFound("version not found")
	}
	if err != nil {
		return err
	}
	d, err := s.versionDetail(ctx, q, v, false)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, d)
	return nil
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	qs := r.URL.Query()
	v := httpx.Validation{}
	limit := parseLimit(r, 50, 200, v)
	arg := store.ListPostsParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter(), RowLimit: int32(limit + 1)} //nolint:gosec // G115: ≤ 201
	for name, dst := range map[string]**uuid.UUID{"brand_id": &arg.BrandID, "campaign_id": &arg.CampaignID, "cursor": &arg.CursorID} {
		if s := qs.Get(name); s != "" {
			id, err := uuid.Parse(s)
			if err != nil {
				v.Add(name, "invalid id")
				continue
			}
			*dst = &id
		}
	}
	if arg.BrandID != nil && !a.CanAccessBrand(*arg.BrandID) {
		return httpx.NotFound("brand not found")
	}
	if st := qs.Get("status"); st != "" {
		arg.Statuses = trimmed(strings.Split(strings.ToUpper(st), ","))
		v.Check(validStatuses(arg.Statuses), "status", "unknown status")
	}
	if q := strings.TrimSpace(qs.Get("q")); q != "" {
		v.Check(utf8.RuneCountInString(q) <= 100, "q", "max 100 characters")
		q = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q)
		arg.Search = &q
	}
	if err := v.Err(); err != nil {
		return err
	}
	rows, err := s.q().ListPosts(ctx, arg)
	if err != nil {
		return err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		c := rows[len(rows)-1].ID.String()
		next = &c
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, p := range rows {
		ids = append(ids, p.ID)
	}
	summaries, err := s.q().ListPostSummaries(ctx, store.ListPostSummariesParams{WorkspaceID: a.WorkspaceID, PostIds: ids})
	if err != nil {
		return err
	}
	byPost := make(map[uuid.UUID]store.ListPostSummariesRow, len(summaries))
	for _, row := range summaries {
		byPost[row.PostID] = row
	}
	series, err := seriesOf(ctx, s.q(), ids)
	if err != nil {
		return err
	}
	out := make([]PostListItem, 0, len(rows))
	for _, p := range rows {
		row := byPost[p.ID]
		if row.Providers == nil {
			row.Providers = []string{}
		}
		out = append(out, PostListItem{PostDTO: toPostDTO(p), CaptionExcerpt: row.Caption, Providers: row.Providers, SeriesID: series[p.ID]})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	return nil
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := approval.LoadPost(r, q, true)
		if err != nil {
			return err
		}
		if post.Status == "PROCESSING" {
			return codedError(http.StatusConflict, "post_processing", nil)
		}
		if err := s.Approval.StopScheduled(ctx, q, post, "post_deleted"); err != nil {
			return err
		}
		if _, err := s.Approval.Supersede(ctx, q, post, "post_deleted"); err != nil {
			return err
		}
		if err := q.SoftDeletePost(ctx, post.ID); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.delete", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"status": post.Status, "title": post.Title}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func (s *Service) handleDuplicate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var out CreateResponse
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		src, err := approval.LoadPost(r, q, false)
		if err != nil {
			return err
		}
		if src.CurrentVersionID == nil {
			return httpx.Conflict("no_content", "post has no content")
		}
		v, err := q.GetPostVersion(ctx, *src.CurrentVersionID)
		if err != nil {
			return err
		}
		c, err := compose.LoadVersion(ctx, q, src, v)
		if err != nil {
			return err
		}
		if b, err := loadBrand(ctx, q, src.BrandID); err != nil {
			return err
		} else if err := errIfArchived(b); err != nil {
			return err
		}
		// Accounts disconnected since then are dropped; media must still be usable.
		c.Targets = slices.DeleteFunc(c.Targets, func(t compose.Target) bool { return t.AccountStatus == "disabled" })
		if err := resolveOwnership(ctx, q, a.WorkspaceID, src.BrandID, &c); err != nil {
			return err
		}
		typ, uid, kid := actorFields(ctx)
		title := src.Title
		if title != "" {
			title = clip("Copy: "+title, 200)
		}
		srcID := src.ID
		post, err := q.CreatePost(ctx, store.CreatePostParams{WorkspaceID: a.WorkspaceID, BrandID: src.BrandID, CampaignID: src.CampaignID, Title: title,
			ContentKind: src.ContentKind, ExpiresAt: src.ExpiresAt, Source: "duplicate", StrictExpiry: src.StrictExpiry, DuplicatedFrom: &srcID, CreatedByType: typ, CreatedByUserID: uid, CreatedByApiKeyID: kid})
		if err != nil {
			return err
		}
		// A copy of an article post must keep following the article (changes and removals).
		if err := q.IntgCopyPostArticle(ctx, store.IntgCopyPostArticleParams{PostID: post.ID, SourceID: src.ID, WorkspaceID: a.WorkspaceID}); err != nil {
			return err
		}
		if err := q.IntgCopyPostSync(ctx, store.IntgCopyPostSyncParams{PostID: post.ID, SourceID: src.ID, WorkspaceID: a.WorkspaceID}); err != nil {
			return err
		}
		nv, err := createVersion(ctx, q, post, c, "duplicated from "+src.ID.String())
		if err != nil {
			return err
		}
		if post, err = q.GetPost(ctx, store.GetPostParams{WorkspaceID: a.WorkspaceID, ID: post.ID}); err != nil {
			return err
		}
		vd, err := s.versionDetail(ctx, q, nv, false)
		if err != nil {
			return err
		}
		_, issues := compose.Check(c, nv.CampaignUtm, false)
		out = CreateResponse{Post: toPostDTO(post), Version: vd, Issues: nonNil(issues)}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &post.BrandID, Action: "post.duplicate", TargetType: "post",
			TargetID: post.ID.String(), Metadata: map[string]any{"source_post_id": src.ID.String()}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, out)
	return nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// PreviewDTO is the per-target rendering with validation.
type PreviewDTO struct {
	ContentHash string             `json:"content_hash"`
	Targets     []compose.Rendered `json:"targets"`
	Issues      []compose.Issue    `json:"issues"`
	Blocking    bool               `json:"blocking"`
}

func preview(c compose.Content, campaignUTM string) PreviewDTO {
	rendered, issues := compose.Check(c, campaignUTM, true)
	return PreviewDTO{ContentHash: hex.EncodeToString(c.Hash()), Targets: nonNil(rendered), Issues: nonNil(issues), Blocking: compose.HasErrors(issues)}
}

func (s *Service) handlePreview(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := s.q()
	post, err := approval.LoadPost(r, q, false)
	if err != nil {
		return err
	}
	vid := post.CurrentVersionID
	if s := r.URL.Query().Get("version_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return httpx.Validation{"version_id": "invalid id"}.Err()
		}
		vid = &id
	}
	if vid == nil {
		return httpx.Conflict("no_content", "post has no content")
	}
	v, err := q.GetPostVersion(ctx, *vid)
	if db.IsNotFound(err) || (err == nil && v.PostID != post.ID) {
		return httpx.NotFound("version not found")
	}
	if err != nil {
		return err
	}
	c, err := compose.LoadVersion(ctx, q, post, v)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, preview(c, v.CampaignUtm))
	return nil
}

// handlePreviewDraft renders unsaved composer content (same body as POST /posts).
func (s *Service) handlePreviewDraft(w http.ResponseWriter, r *http.Request) error {
	var req contentRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	st := draftState{}
	if err := req.apply(&st); err != nil {
		return err
	}
	q := s.q()
	b, err := loadBrand(ctx, q, req.BrandID)
	if err != nil {
		return err
	}
	if err := resolveOwnership(ctx, q, a.WorkspaceID, b.ID, &st.Content); err != nil {
		return err
	}
	camp := ""
	if st.Content.CampaignID != nil {
		camp = compose.CampaignUTM(ctx, q, store.Post{WorkspaceID: a.WorkspaceID, CampaignID: st.Content.CampaignID})
	}
	httpx.Data(w, http.StatusOK, preview(st.Content, camp))
	return nil
}
