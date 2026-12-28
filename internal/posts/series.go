package posts

import (
	"bytes"
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/store"
)

// CopyForOccurrence creates the post of one occurrence of a series: a DRAFT with the content of the source version,
// owned by the person who set the series up, so that the approval rules treat it as theirs. authorType is who wrote
// the source version (an AI-written text stays AI-written). The approval of the source is never copied. asSeen is false
// when the campaign or the expiry of the source changed after that version: the copy then says something nobody has read.
// An account disconnected since does not count as such a change: the others get exactly what was read, as with a single
// post that is already scheduled (ADR-022).
func CopyForOccurrence(ctx context.Context, q *store.Queries, src store.Post, v store.PostVersion, creator uuid.UUID) (post store.Post, nv store.PostVersion, c compose.Content, asSeen bool, err error) {
	if c, err = compose.LoadVersion(ctx, q, src, v); err != nil {
		return post, nv, c, false, err
	}
	asSeen = bytes.Equal(c.Hash(), v.ContentHash)
	// Accounts disconnected since then are left out; media must still be usable.
	c.Targets = slices.DeleteFunc(c.Targets, func(t compose.Target) bool { return t.AccountStatus == "disabled" })
	c.Media = slices.DeleteFunc(c.Media, func(m compose.Media) bool {
		return m.TargetAccountID != nil && !slices.ContainsFunc(c.Targets, func(t compose.Target) bool { return t.SocialAccountID == *m.TargetAccountID })
	})
	if err := resolveSaved(ctx, q, src.WorkspaceID, src.BrandID, &c); err != nil {
		return post, nv, c, false, err
	}
	srcID := src.ID
	post, err = q.CreatePost(ctx, store.CreatePostParams{WorkspaceID: src.WorkspaceID, BrandID: src.BrandID, CampaignID: src.CampaignID, Title: src.Title,
		ContentKind: src.ContentKind, ExpiresAt: src.ExpiresAt, Source: "recurring", StrictExpiry: src.StrictExpiry, DuplicatedFrom: &srcID,
		CreatedByType: v.CreatedByType, CreatedByUserID: &creator})
	if err != nil {
		return post, nv, c, false, err
	}
	// A copy of an article post keeps following the article (changes and removals).
	if err := q.IntgCopyPostArticle(ctx, store.IntgCopyPostArticleParams{PostID: post.ID, SourceID: src.ID, WorkspaceID: src.WorkspaceID}); err != nil {
		return post, nv, c, false, err
	}
	if err := q.IntgCopyPostSync(ctx, store.IntgCopyPostSyncParams{PostID: post.ID, SourceID: src.ID, WorkspaceID: src.WorkspaceID}); err != nil {
		return post, nv, c, false, err
	}
	if nv, err = createVersionAs(ctx, q, post, c, v.CampaignUtm, "occurrence of "+src.ID.String(), v.CreatedByType, &creator, v.CreatedByApiKeyID); err != nil {
		return post, nv, c, false, err
	}
	post, err = q.GetPost(ctx, store.GetPostParams{WorkspaceID: src.WorkspaceID, ID: post.ID})
	return post, nv, c, asSeen, err
}

// seriesOf maps each post of a recurring post, and the post it repeats, to the series.
func seriesOf(ctx context.Context, q *store.Queries, ids []uuid.UUID) (map[uuid.UUID]*uuid.UUID, error) {
	rows, err := q.SeriesOfPosts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]*uuid.UUID, len(rows))
	for _, r := range rows {
		if r.PostID != nil {
			id := r.SeriesID
			out[*r.PostID] = &id
		}
	}
	return out, nil
}
