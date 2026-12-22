package auth

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// A password reset ends sessions and connected apps, but not API keys: they are used by programs that would all stop.
// The person is shown the keys that still work and may revoke them right there, without signing in first: someone who
// resets because an account was taken over may be facing a key the intruder made.

const (
	keyReviewTTL = 30 * time.Minute
	keyReviewAAD = "password_reset_keys"
)

// keyReview is what the sealed token of a finished password reset carries.
type keyReview struct {
	User    uuid.UUID `json:"u"`
	Expires time.Time `json:"e"`
}

// APIKeyStillValid describes one key after a password reset.
type APIKeyStillValid struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Prefix        string     `json:"prefix"`
	WorkspaceName string     `json:"workspace_name"`
	CreatedAt     time.Time  `json:"created_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	ExpiresAt     *time.Time `json:"expires_at"`
}

// keysAfterReset lists the keys of a user that still work; nil when there are none.
func (s *Service) keysAfterReset(r *http.Request, userID uuid.UUID) (map[string]any, error) {
	rows, err := s.q().ListLiveAPIKeysCreatedBy(r.Context(), userID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	out := make([]APIKeyStillValid, 0, len(rows))
	for _, k := range rows {
		out = append(out, APIKeyStillValid{ID: k.ID, Name: k.Name, Prefix: k.Prefix, WorkspaceName: k.WorkspaceName, CreatedAt: k.CreatedAt, LastUsedAt: k.LastUsedAt, ExpiresAt: k.ExpiresAt})
	}
	raw, err := json.Marshal(keyReview{User: userID, Expires: s.now().Add(keyReviewTTL)})
	if err != nil {
		return nil, err
	}
	token, err := s.Keys.Encrypt(raw, keyReviewAAD)
	if err != nil {
		return nil, err
	}
	return map[string]any{"api_keys": out, "revoke_token": token}, nil
}

type revokeKeysRequest struct {
	Token  string      `json:"revoke_token"`
	KeyIDs []uuid.UUID `json:"key_ids"`
}

// handleResetRevokeKeys revokes keys of the person who just reset their password.
func (s *Service) handleResetRevokeKeys(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := s.limit(ctx, ruleRevokeKeys, httpx.RateKey(ctx)); err != nil {
		return err
	}
	var req revokeKeysRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	invalid := httpx.BadRequest("invalid_token", "the reset link is invalid or expired")
	if len(req.Token) > 500 || len(req.KeyIDs) == 0 || len(req.KeyIDs) > 100 {
		return invalid
	}
	var review keyReview
	raw, err := s.Keys.Decrypt(req.Token, keyReviewAAD)
	if err != nil || json.Unmarshal(raw, &review) != nil || s.now().After(review.Expires) {
		return invalid
	}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		revoked, err := q.RevokeAPIKeysOfCreator(ctx, store.RevokeAPIKeysOfCreatorParams{CreatedBy: review.User, Ids: req.KeyIDs})
		if err != nil {
			return err
		}
		for _, k := range revoked {
			if err := s.record(ctx, q, r, audit.Entry{WorkspaceID: &k.WorkspaceID, Action: "apikey.revoke", ActorUserID: &review.User, TargetType: "api_key", TargetID: k.ID.String(),
				Metadata: map[string]any{"after": "password_reset"}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
