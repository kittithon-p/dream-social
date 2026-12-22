package scheduling

import (
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/store"
)

// PauseScope identifies what a target would publish to.
type PauseScope struct {
	WorkspaceID uuid.UUID
	BrandID     uuid.UUID
	AccountID   uuid.UUID
	ContentKind string // posts.content_kind (feed, reel, poster ...)
	Format      string // post_targets.content_format (feed, reel, short ...)
}

// KindMatches reports whether a pause for pauseKind covers a post of contentKind published as format. A "reel" pause
// also covers Reels/Shorts formats of a video post.
func KindMatches(pauseKind, contentKind, format string) bool {
	if pauseKind == contentKind || pauseKind == format {
		return true
	}
	return pauseKind == "reel" && (format == "reel" || format == "short")
}

// MatchPause returns the strongest active pause covering scope: emergency_stop > account_paused > queue_paused.
// pauses must already be filtered to active rows (ListActivePauses).
func MatchPause(pauses []store.QueuePause, s PauseScope) (string, *store.QueuePause) {
	rank := map[string]int{"": 0, CodeQueuePaused: 1, CodeAccountPaused: 2, CodeEmergencyStop: 3}
	best, idx := "", -1
	for i, p := range pauses {
		if p.WorkspaceID != s.WorkspaceID || p.ResumedAt != nil {
			continue
		}
		code := ""
		switch {
		case p.BrandID == nil: // workspace-wide
			code = CodeQueuePaused
			if p.IsEmergency {
				code = CodeEmergencyStop
			}
		case *p.BrandID != s.BrandID:
			continue
		default:
			if p.SocialAccountID != nil && *p.SocialAccountID != s.AccountID {
				continue
			}
			if p.ContentKind != nil && !KindMatches(*p.ContentKind, s.ContentKind, s.Format) {
				continue
			}
			code = CodeQueuePaused
			if p.SocialAccountID != nil && p.ContentKind == nil {
				code = CodeAccountPaused
			}
			if p.IsEmergency {
				code = CodeEmergencyStop
			}
		}
		if rank[code] > rank[best] {
			best, idx = code, i
		}
	}
	if idx < 0 {
		return "", nil
	}
	return best, &pauses[idx]
}
