package posts

// Draft creation for in-process producers (TCAS reminders, automation rules). Unlike the HTTP handlers there is no
// request principal: the caller states who the author is, which the approval rules rely on.

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Author types of generated content. AuthorSystem is for fixed templates; AuthorAutomation must be used when AI wrote
// the text, so the approval rules treat the post as AI-created.
const (
	AuthorSystem     = "system"
	AuthorAutomation = "automation"
)

// Draft describes a post to create.
type Draft struct {
	WorkspaceID uuid.UUID
	BrandID     uuid.UUID
	Title       string
	Author      string // AuthorSystem or AuthorAutomation
	Content     compose.Content
	Note        string
	ExpiresAt   *time.Time
	// StrictExpiry makes ExpiresAt hold even when the brand lets expired content go out: for texts that are only true
	// until then ("3 days left").
	StrictExpiry bool
}

// wholeSecond drops the part of a time that the content hash does not count.
func wholeSecond(at *time.Time) *time.Time {
	if at == nil {
		return nil
	}
	t := at.Truncate(time.Second)
	return &t
}

// CreateDraft creates a DRAFT post with its first version inside the transaction of q. Target accounts and media must
// belong to the brand.
func CreateDraft(ctx context.Context, q *store.Queries, d Draft) (store.Post, store.PostVersion, error) {
	var v store.PostVersion
	if b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: d.WorkspaceID, ID: d.BrandID}); err != nil {
		return store.Post{}, v, err
	} else if err := errIfArchived(b); err != nil {
		return store.Post{}, v, err
	}
	d.ExpiresAt = wholeSecond(d.ExpiresAt)
	d.Content.ExpiresAt = d.ExpiresAt
	if d.Content.ContentKind == "" {
		d.Content.ContentKind = "feed"
	}
	if err := resolveOwnership(ctx, q, d.WorkspaceID, d.BrandID, &d.Content); err != nil {
		return store.Post{}, v, err
	}
	post, err := q.CreatePost(ctx, store.CreatePostParams{WorkspaceID: d.WorkspaceID, BrandID: d.BrandID, CampaignID: d.Content.CampaignID, Title: clip(d.Title, 200),
		ContentKind: d.Content.ContentKind, ExpiresAt: d.ExpiresAt, Source: "automation", CreatedByType: d.Author, StrictExpiry: d.StrictExpiry})
	if err != nil {
		return post, v, err
	}
	if v, err = createVersionAs(ctx, q, post, d.Content, compose.CampaignUTM(ctx, q, post), d.Note, d.Author, nil, nil); err != nil {
		return post, v, err
	}
	post, err = q.GetPost(ctx, store.GetPostParams{WorkspaceID: d.WorkspaceID, ID: post.ID})
	return post, v, err
}

// ReviseDraft adds a new version with new generated content to a post and updates its expiry. The caller withdraws
// any approval of the old version and holds the post lock.
func ReviseDraft(ctx context.Context, q *store.Queries, post store.Post, d Draft) (store.Post, store.PostVersion, error) {
	var v store.PostVersion
	d.ExpiresAt = wholeSecond(d.ExpiresAt)
	d.Content.ExpiresAt = d.ExpiresAt
	if d.Content.ContentKind == "" {
		d.Content.ContentKind = post.ContentKind
	}
	if err := resolveOwnership(ctx, q, post.WorkspaceID, post.BrandID, &d.Content); err != nil {
		return post, v, err
	}
	post, err := q.UpdatePostMeta(ctx, store.UpdatePostMetaParams{Title: clip(d.Title, 200), ContentKind: d.Content.ContentKind, CampaignID: post.CampaignID,
		ExpiresAt: d.ExpiresAt, ID: post.ID})
	if err != nil {
		return post, v, err
	}
	if v, err = createVersionAs(ctx, q, post, d.Content, compose.CampaignUTM(ctx, q, post), d.Note, d.Author, nil, nil); err != nil {
		return post, v, err
	}
	post, err = q.GetPost(ctx, store.GetPostParams{WorkspaceID: post.WorkspaceID, ID: post.ID})
	return post, v, err
}
