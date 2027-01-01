package integrations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/store"
)

const (
	maxTitle   = 500
	maxExcerpt = 2000
	maxBody    = 100_000
	maxTags    = 30
)

// Incoming is one article as reported by a content source.
type Incoming struct {
	ExternalID  string
	URL         string
	Title       string
	Excerpt     string
	Body        string // plain text
	ImageURL    string
	Tags        []string
	Status      string // published | scheduled | draft | unpublished | deleted
	PublishedAt *time.Time
	UpdatedAt   *time.Time
	ExpiresAt   *time.Time

	// asReadBefore holds title, excerpt and body of a source that reads HTML, as they were read while header, footer and
	// aside were left out of an article.
	asReadBefore *[3]string
}

// source is where an article comes from: an integration, or nil integration for a manual import.
type source struct {
	workspaceID   uuid.UUID
	brandID       uuid.UUID
	integrationID *uuid.UUID
	silent        bool // store without emitting events (first RSS sync of a backlog)
	// byAI holds the event back instead: an AI client chose the URL, so it must not set automation rules off. The next
	// import by a person or an integration announces it.
	byAI bool
}

func clipRunes(s string, n int) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func (in *Incoming) normalize() {
	in.URL = strings.TrimSpace(in.URL)
	in.Title = clipRunes(strings.TrimSpace(in.Title), maxTitle)
	in.Excerpt = clipRunes(strings.TrimSpace(in.Excerpt), maxExcerpt)
	in.Body = clipRunes(strings.TrimSpace(in.Body), maxBody)
	in.ExternalID = clipRunes(strings.TrimSpace(in.ExternalID), maxExcerpt)
	tags := []string{}
	for _, t := range in.Tags {
		if t = clipRunes(strings.TrimSpace(t), 100); t != "" && len(tags) < maxTags {
			tags = append(tags, t)
		}
	}
	in.Tags = tags
	if _, err := safehttp.ValidateURL(in.ImageURL); err != nil {
		in.ImageURL = ""
	}
}

func (in Incoming) hash() []byte {
	fields := []any{in.URL, in.Title, in.Excerpt, in.Body, in.ImageURL, in.Tags, in.ExpiresAt}
	if in.asReadBefore != nil {
		// A text read with its header, footer and aside says so, even where it has none: one it gets later is an edit.
		fields = append(fields, "whole")
	}
	raw, _ := json.Marshal(fields)
	sum := sha256.Sum256(raw)
	return sum[:]
}

// readBefore tells whether stored is the hash of this same article as it was read before, so that the difference is in
// the reading and not in the article.
func (in Incoming) readBefore(stored []byte) bool {
	if in.asReadBefore == nil {
		return false
	}
	in.Title, in.Excerpt, in.Body = in.asReadBefore[0], in.asReadBefore[1], in.asReadBefore[2]
	in.asReadBefore = nil // the earlier reading carried no mark
	in.normalize()
	return slices.Equal(stored, in.hash())
}

func removedStatus(s string) bool { return s == "unpublished" || s == "deleted" || s == "draft" }

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// findArticle returns the stored article for an incoming one, matching the source id first and then the URL.
func findArticle(ctx context.Context, q *store.Queries, src source, externalID, url string) (*store.Article, error) {
	if src.integrationID != nil && externalID != "" {
		a, err := q.IntgGetArticleByExternal(ctx, store.IntgGetArticleByExternalParams{IntegrationID: src.integrationID, ExternalID: &externalID})
		if err == nil {
			return &a, nil
		}
		if !db.IsNotFound(err) {
			return nil, err
		}
	}
	if url == "" {
		return nil, nil
	}
	a, err := q.IntgGetArticleByURL(ctx, store.IntgGetArticleByURLParams{WorkspaceID: src.workspaceID, BrandID: src.brandID, Url: url})
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// upsertArticle stores one article inside the transaction of q, applies its effect on unpublished posts and emits an
// article event. The returned event is empty when nothing relevant changed.
func (s *Service) upsertArticle(ctx context.Context, q *store.Queries, src source, in Incoming) (store.Article, string, error) {
	in.normalize()
	if _, err := safehttp.ValidateURL(in.URL); err != nil {
		return store.Article{}, "", errInvalidArticle("article has no valid http(s) url")
	}
	if in.Title == "" {
		return store.Article{}, "", errInvalidArticle("article has no title")
	}
	old, err := findArticle(ctx, q, src, in.ExternalID, in.URL)
	if err != nil {
		return store.Article{}, "", err
	}
	hash := in.hash()
	if old == nil {
		a, err := q.IntgInsertArticle(ctx, store.IntgInsertArticleParams{WorkspaceID: src.workspaceID, BrandID: src.brandID, IntegrationID: src.integrationID,
			ExternalID: strOrNil(in.ExternalID), Url: in.URL, Title: in.Title, Excerpt: in.Excerpt, BodyText: in.Body, FeatureImageUrl: strOrNil(in.ImageURL),
			Tags: in.Tags, Status: in.Status, PublishedAt: in.PublishedAt, SourceUpdatedAt: in.UpdatedAt, ContentHash: hash})
		if err != nil {
			return a, "", err
		}
		if in.ExpiresAt != nil {
			if err := q.IntgSetArticleExpiry(ctx, store.IntgSetArticleExpiryParams{ExpiresAt: in.ExpiresAt, ID: a.ID}); err != nil {
				return a, "", err
			}
			a.ExpiresAt = in.ExpiresAt
		}
		event := ""
		if a.Status == "published" {
			event = EventPublished
		}
		return a, event, s.emit(ctx, q, src, a, event)
	}
	// Another integration of the same brand owns this URL: it stays the authority (no ping-pong between sources).
	if old.IntegrationID != nil && (src.integrationID == nil || *old.IntegrationID != *src.integrationID) {
		return *old, "", nil
	}
	// Late or replayed delivery of an older revision. A withdrawn article comes back only with a newer timestamp.
	if old.SourceUpdatedAt != nil && in.UpdatedAt != nil {
		if in.UpdatedAt.Before(*old.SourceUpdatedAt) || (removedStatus(old.Status) && !in.UpdatedAt.After(*old.SourceUpdatedAt)) {
			return *old, "", nil
		}
	}
	// The fuller text of an unedited article is stored, but it is not an edit: its posts stay as they are.
	changed := !slices.Equal(old.ContentHash, hash) && !in.readBefore(old.ContentHash)
	rev := old.Revision
	if changed || old.Status != in.Status {
		rev++
	}
	published := in.PublishedAt
	if published == nil {
		published = old.PublishedAt
	}
	updated := in.UpdatedAt
	if updated == nil {
		updated = old.SourceUpdatedAt
	}
	ext := strOrNil(in.ExternalID)
	if ext == nil {
		ext = old.ExternalID
	}
	a, err := q.IntgUpdateArticle(ctx, store.IntgUpdateArticleParams{IntegrationID: src.integrationID, ExternalID: ext, Url: in.URL, Title: in.Title,
		Excerpt: in.Excerpt, BodyText: in.Body, FeatureImageUrl: strOrNil(in.ImageURL), Tags: in.Tags, Status: in.Status, PublishedAt: published,
		SourceUpdatedAt: updated, ContentHash: hash, Revision: rev, ID: old.ID})
	if err != nil {
		return a, "", err
	}
	if err := q.IntgSetArticleExpiry(ctx, store.IntgSetArticleExpiryParams{ExpiresAt: in.ExpiresAt, ID: a.ID}); err != nil {
		return a, "", err
	}
	a.ExpiresAt = in.ExpiresAt
	event := ""
	switch {
	case old.Status != "published" && a.Status == "published":
		event = EventPublished
	case old.Status == "published" && a.Status != "published":
		event = EventUnpublished
	case a.Status == "published" && changed:
		event = EventUpdated
	}
	if event != "" {
		if err := s.enqueuePostSync(ctx, q, a); err != nil {
			return a, "", err
		}
	}
	return a, event, s.emit(ctx, q, src, a, event)
}

// removeArticle marks a known article unpublished or deleted and cancels its unpublished posts. Unknown articles are
// ignored.
func (s *Service) removeArticle(ctx context.Context, q *store.Queries, src source, externalID, url, status string, at *time.Time) (string, error) {
	old, err := findArticle(ctx, q, src, externalID, url)
	if err != nil || old == nil || old.Status == status {
		return "", err
	}
	if old.IntegrationID != nil && (src.integrationID == nil || *old.IntegrationID != *src.integrationID) {
		return "", nil
	}
	// A late or retried removal must not undo a newer publication.
	if at != nil && old.SourceUpdatedAt != nil && at.Before(*old.SourceUpdatedAt) {
		return "", nil
	}
	a, err := q.IntgSetArticleStatus(ctx, store.IntgSetArticleStatusParams{Status: status, SourceUpdatedAt: at, ID: old.ID})
	if err != nil {
		return "", err
	}
	event := EventUnpublished
	if status == "deleted" {
		event = EventDeleted
	}
	if err := s.enqueuePostSync(ctx, q, a); err != nil {
		return "", err
	}
	return event, s.emit(ctx, q, src, a, event)
}

func (s *Service) emit(ctx context.Context, q *store.Queries, src source, a store.Article, event string) error {
	if src.byAI {
		if event != EventPublished && event != EventUpdated {
			return nil
		}
		return q.IntgHoldArticleEvent(ctx, store.IntgHoldArticleEventParams{Event: event, ID: a.ID})
	}
	if src.silent {
		return nil
	}
	if held := a.UnannouncedEvent; held != nil {
		if err := q.IntgClearArticleEvent(ctx, a.ID); err != nil {
			return err
		}
		if a.Status == "published" && (event == "" || event == EventUpdated) {
			event = *held
		}
	}
	if event == "" {
		return nil
	}
	if _, err := outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicArticleEvent, ArticleEvent{WorkspaceID: a.WorkspaceID, BrandID: a.BrandID,
		ArticleID: a.ID, Event: event, Revision: a.Revision}, time.Time{}); err != nil {
		return err
	}
	return audit.Record(ctx, q, "", audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &a.BrandID, Action: "article." + event,
		TargetType: "article", TargetID: a.ID.String(), Metadata: map[string]any{"revision": a.Revision}})
}
