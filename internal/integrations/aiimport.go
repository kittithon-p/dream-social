package integrations

// Imports by AI clients. They start no automation rule (see source.byAI), and one that would take posts off the
// calendar needs a confirmation bound to the exact page content.

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/store"
)

type confirmedImportKey struct{}

// WithConfirmedImport says the caller confirmed importing the page whose content hash ImportPreview reported.
func WithConfirmedImport(ctx context.Context, contentHash string) context.Context {
	return context.WithValue(ctx, confirmedImportKey{}, contentHash)
}

// ImportPreview is what importing a URL would do to posts that already exist.
type ImportPreview struct {
	URL         string     `json:"url"`
	Title       string     `json:"title"`
	ContentHash string     `json:"content_hash"`
	ArticleID   *uuid.UUID `json:"article_id"`
	Changed     bool       `json:"content_changed"`
	// AffectedPosts are unsent posts that would be taken off the calendar and sent back for review.
	AffectedPosts []uuid.UUID `json:"affected_post_ids"`
}

// fetchPage reads an article page for a manual import.
func (s *Service) fetchPage(ctx context.Context, rawURL string) (Incoming, error) {
	res, err := s.Fetcher.Get(ctx, strings.TrimSpace(rawURL))
	if errors.Is(err, safehttp.ErrBlocked) {
		return Incoming{}, httpx.Unprocessable("ssrf_blocked", "this address is not allowed")
	}
	if err != nil || res.StatusCode != http.StatusOK {
		return Incoming{}, httpx.Unprocessable("fetch_failed", "the page could not be read")
	}
	final := *res.FinalURL
	final.Fragment = ""
	meta := safehttp.ParseOpenGraph(res.Body, &final)
	return Incoming{URL: final.String(), Title: meta.Title, Excerpt: meta.Description, ImageURL: meta.ImageURL, Body: plainText(string(res.Body), true),
		Status: "published"}, nil
}

// PreviewImport fetches the page and changes nothing. The caller checks access to the brand.
func (s *Service) PreviewImport(ctx context.Context, workspaceID, brandID uuid.UUID, rawURL string) (ImportPreview, error) {
	in, err := s.fetchPage(ctx, rawURL)
	if err != nil {
		return ImportPreview{}, err
	}
	in.normalize()
	return importImpact(ctx, s.q(), source{workspaceID: workspaceID, brandID: brandID}, in)
}

// importImpact reports what a manual import of in would do.
func importImpact(ctx context.Context, q *store.Queries, src source, in Incoming) (ImportPreview, error) {
	out := ImportPreview{URL: in.URL, Title: in.Title, ContentHash: hex.EncodeToString(in.hash()), AffectedPosts: []uuid.UUID{}}
	old, err := findArticle(ctx, q, src, "", in.URL)
	if err != nil || old == nil {
		return out, err
	}
	out.ArticleID = &old.ID
	// An article owned by an integration is not touched by a manual import.
	out.Changed = old.IntegrationID == nil && hex.EncodeToString(old.ContentHash) != out.ContentHash
	if !out.Changed {
		return out, nil
	}
	ids, err := q.IntgListArticlePosts(ctx, store.IntgListArticlePostsParams{WorkspaceID: src.workspaceID, ArticleID: &old.ID})
	if err != nil {
		return out, err
	}
	for _, id := range ids {
		p, err := q.GetPost(ctx, store.GetPostParams{WorkspaceID: src.workspaceID, ID: id})
		if db.IsNotFound(err) {
			continue
		}
		if err != nil {
			return out, err
		}
		if pausable[p.Status] {
			out.AffectedPosts = append(out.AffectedPosts, id)
		}
	}
	return out, nil
}

// requireConfirmation refuses an AI client's import that would unschedule posts without a matching confirmation.
func requireConfirmation(ctx context.Context, q *store.Queries, src source, in Incoming) error {
	if !src.byAI {
		return nil
	}
	in.normalize()
	impact, err := importImpact(ctx, q, src, in)
	if err != nil || len(impact.AffectedPosts) == 0 {
		return err
	}
	if h, _ := ctx.Value(confirmedImportKey{}).(string); h == impact.ContentHash {
		return nil
	}
	return httpx.Conflict("confirmation_required", "this import would take scheduled or approved posts off the calendar: run dry_run and confirm")
}

func isAI(p *identity.Principal) bool { return p != nil && (p.IsMCP() || p.IsAIAgent) }
