package auth

import (
	"context"
	"errors"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

// ErrNoSuchUser is returned by operator actions for an address without an account.
var ErrNoSuchUser = errors.New("no account with this e-mail address")

// ResetTwoFactor turns 2FA off for a user who is locked out. It is an operator action (the "users reset-2fa" command),
// never reachable over HTTP: it ends every session and connected app and tells the owner by e-mail.
func (s *Service) ResetTwoFactor(ctx context.Context, email string) error {
	var u store.User
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		if u, err = q.GetUserByEmail(ctx, NormalizeEmail(email)); db.IsNotFound(err) {
			return ErrNoSuchUser
		} else if err != nil {
			return err
		}
		if err := q.DisableUserTOTP(ctx, u.ID); err != nil {
			return err
		}
		if err := q.DeleteRecoveryCodes(ctx, u.ID); err != nil {
			return err
		}
		if _, err := q.RevokeUserSessions(ctx, store.RevokeUserSessionsParams{UserID: u.ID, Reason: ptr("2fa_reset_by_operator")}); err != nil {
			return err
		}
		if _, err := oauthserver.RevokeAllForUser(ctx, q, u.ID, "2fa_disabled"); err != nil {
			return err
		}
		if err := s.securityNotice(ctx, q, u, "two_factor_disabled"); err != nil {
			return err
		}
		return audit.Record(ctx, q, "operator command", audit.Entry{Action: "user.2fa_reset_by_operator", TargetType: "user", TargetID: u.ID.String()})
	})
	if err != nil {
		return err
	}
	if s.Limiter != nil {
		s.resetLimits(ctx, rulesMFASignIn, u.ID.String())
		s.resetLimits(ctx, rulesMFAAction, u.ID.String())
	}
	return nil
}
