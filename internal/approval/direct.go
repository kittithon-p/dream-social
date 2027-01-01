package approval

// Publishing without an approval: whoever holds posts.publish for the brand decides alone. The approval policy is for
// everybody else.

import (
	"context"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/events"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// MayPublishDirectly reports whether the caller may publish or schedule the post without an approval. AI agents and MCP
// clients never do, even with a publish scope: what an AI does waits for a person. An ordinary API key does, unless the
// brand waits for a person for whatever such a key sends (ADR-023).
func MayPublishDirectly(ctx context.Context, q *store.Queries, post store.Post) (bool, error) {
	a, p := identity.AccessFrom(ctx), identity.PrincipalFrom(ctx)
	if a == nil || p == nil || p.IsAIAgent || p.IsMCP() || !a.Has(rbac.PermPostsPublish) || a.WorkspaceID != post.WorkspaceID || !a.CanAccessBrand(post.BrandID) {
		return false, nil
	}
	if !ByOrdinaryKey(p) {
		return true, nil
	}
	wait, err := KeysWaitForAPerson(ctx, q, post.WorkspaceID, post.BrandID)
	return err == nil && !wait, err
}

// ByOrdinaryKey reports whether the caller is an API key that is not marked as an AI agent.
func ByOrdinaryKey(p *identity.Principal) bool { return p != nil && p.IsAPIKey() && !p.IsAIAgent }

// KeysWaitForAPerson reports whether nothing an ordinary API key does releases a post of the brand: only the approval of a
// signed-in person does. It asks who acts, not who wrote the text. Every action asks the brand as it is then, never the
// snapshot of an approval request.
func KeysWaitForAPerson(ctx context.Context, q *store.Queries, workspaceID, brandID uuid.UUID) (bool, error) {
	b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: workspaceID, ID: brandID})
	if err != nil {
		return false, err
	}
	return PolicyFor(b).ViaAPIKey == workspace.ViaKeyWait, nil
}

// CheckSeen refuses to go on when the version the caller looked at is no longer the current one, so that nobody publishes a
// text somebody else changed in the meantime. A request that names no version is not checked, and releases nothing.
func CheckSeen(post store.Post, seen *uuid.UUID) error {
	if seen == nil || (post.CurrentVersionID != nil && *post.CurrentVersionID == *seen) {
		return nil
	}
	return versionConflict(post)
}

func versionConflict(post store.Post) error {
	e := httpx.Coded(http.StatusConflict, "version_conflict", nil)
	e.Details = map[string]string{"lock_version": strconv.Itoa(int(post.LockVersion))}
	return e
}

// Release clears a version for publishing on the authority of actor, whose right to publish the caller has checked. The
// record names the person and says that nobody approved. A request still waiting for a reviewer is closed by it, and its
// author is told. The caller holds the post lock.
func (s *Service) Release(ctx context.Context, q *store.Queries, post store.Post, v store.PostVersion, c compose.Content, actor Actor) error {
	req, err := q.GetOpenApprovalForPost(ctx, post.ID)
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	waiting := err == nil && req.PostVersionID == v.ID
	if !waiting {
		if _, err := s.Supersede(ctx, q, post, "resubmitted"); err != nil {
			return err
		}
		policy, err := s.assess(ctx, q, post, c, actor)
		if err != nil {
			return err
		}
		policy.auto = false // a person released it, whatever the brand would have approved by itself
		if req, err = s.open(ctx, q, post, v, policy, 0, actor); err != nil {
			return err
		}
	}
	if err := s.history(ctx, q, req, clampLevel(int(req.LevelsApproved)+1), actionRelease, "", actor); err != nil {
		return err
	}
	if err := q.UpdateApprovalRequest(ctx, store.UpdateApprovalRequestParams{Status: actionApprove, LevelsApproved: req.LevelsApproved, ID: req.ID}); err != nil {
		return err
	}
	if err := s.markApproved(ctx, q, post, v.ID); err != nil || !waiting {
		return err
	}
	announce(ctx, q, post, events.ApprovalDecided, "APPROVED", actionRelease)
	if s.Notifier == nil {
		return nil
	}
	_, err = s.Notifier.ApprovalDecided(ctx, q, post.WorkspaceID, post.BrandID, post.ID, post.Title, actionRelease, "", decisionRecipients(req, post), actor.UserID)
	return err
}
