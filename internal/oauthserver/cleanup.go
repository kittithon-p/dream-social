package oauthserver

import (
	"context"
	"time"

	"github.com/kittithon-p/dream-social/internal/store"
)

// retention is how long dead codes and tokens are kept for investigation.
const retention = 30 * 24 * time.Hour

// CleanupExpired deletes authorization codes 30 days after they expired, and token families 30 days after their last
// row expired or was revoked. Client registrations nobody ever approved go after 30 days too. It returns the number of rows deleted. The scheduler calls it periodically.
func (s *Service) CleanupExpired(ctx context.Context) (int64, error) {
	q := store.New(s.Pool)
	cutoff := s.now().Add(-retention)
	codes, err := q.DeleteExpiredOAuthCodes(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	tokens, err := q.DeleteDeadOAuthTokenFamilies(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	clients, err := q.DeleteUnusedOAuthClients(ctx, cutoff)
	return codes + tokens + clients, err
}
