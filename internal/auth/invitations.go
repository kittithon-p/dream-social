package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// InvitationTTL is how long an invitation link stays valid.
const InvitationTTL = invitationTTL

var errInvalidInvitation = httpx.NotFound("the invitation is invalid, expired or already used")

// SenderMayStillGive reports whether the sender of an invitation could send it today: an active member, with an active
// account, who may invite to its role and brands. Brands deleted since then are left out, as accepting leaves them out.
func SenderMayStillGive(ctx context.Context, q *store.Queries, inv store.Invitation) (bool, error) {
	if inv.InvitedBy == nil {
		return false, nil
	}
	u, err := q.GetUserByID(ctx, *inv.InvitedBy)
	if db.IsNotFound(err) || (err == nil && u.Status != "active") {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	m, err := q.GetMembership(ctx, store.GetMembershipParams{WorkspaceID: inv.WorkspaceID, UserID: u.ID})
	if db.IsNotFound(err) || (err == nil && m.Status != "active") {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	perms, err := q.ListRolePermissionKeys(ctx, m.RoleID)
	if err != nil {
		return false, err
	}
	var own []uuid.UUID
	if !m.AllBrands {
		if own, err = q.ListMemberBrandIDs(ctx, m.ID); err != nil {
			return false, err
		}
	}
	given, err := q.ListRolePermissionKeys(ctx, inv.RoleID)
	if err != nil {
		return false, err
	}
	var brands []uuid.UUID
	if !inv.AllBrands {
		if brands, err = q.CountBrandsInWorkspace(ctx, store.CountBrandsInWorkspaceParams{WorkspaceID: inv.WorkspaceID, Ids: inv.BrandIds}); err != nil {
			return false, err
		}
	}
	access := rbac.NewAccess(inv.WorkspaceID, m.RoleKey, m.RoleName, perms, m.AllBrands, own)
	return access.MayInvite(given, inv.AllBrands, brands), nil
}

// openInvitation returns the invitation of a token. One whose sender could not send it today is refused like a
// cancelled one, however the sender lost that access.
func openInvitation(ctx context.Context, q *store.Queries, token string) (store.Invitation, error) {
	inv, err := q.GetOpenInvitationByToken(ctx, security.HashToken(token))
	if db.IsNotFound(err) {
		return inv, errInvalidInvitation
	}
	if err != nil {
		return inv, err
	}
	ok, err := SenderMayStillGive(ctx, q, inv)
	if err == nil && !ok {
		err = errInvalidInvitation
	}
	return inv, err
}

func (s *Service) handleInvitationLookup(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := s.limit(ctx, ruleInvitationIP, httpx.RateKey(ctx)); err != nil {
		return err
	}
	token := r.URL.Query().Get("token")
	if token == "" || len(token) > 200 {
		return errInvalidInvitation
	}
	var out map[string]any
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		inv, err := openInvitation(ctx, q, token)
		if err != nil {
			return err
		}
		ws, err := q.GetWorkspace(ctx, inv.WorkspaceID)
		if err != nil {
			return err
		}
		role, err := q.GetRoleForWorkspace(ctx, store.GetRoleForWorkspaceParams{ID: inv.RoleID, WorkspaceID: &inv.WorkspaceID})
		if err != nil {
			return err
		}
		_, err = q.GetUserByEmail(ctx, inv.Email)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		out = map[string]any{"workspace_name": ws.Name, "email": inv.Email, "role_key": role.Key, "role_name": role.Name, "user_exists": err == nil, "expires_at": inv.ExpiresAt}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type acceptRequest struct {
	Token       string `json:"token"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

// handleInvitationAccept joins the invited e-mail's account to the workspace. New users set a display name and password;
// existing users must prove ownership by being signed in as that e-mail, or by supplying the account password.
func (s *Service) handleInvitationAccept(w http.ResponseWriter, r *http.Request) error {
	var req acceptRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	if err := s.limit(ctx, ruleInvitationIP, httpx.RateKey(ctx)); err != nil {
		return err
	}
	if req.Token == "" || len(req.Token) > 200 {
		return errInvalidInvitation
	}
	if len(req.Password) > 1024 {
		return httpx.Validation{"password": "too long"}.Err()
	}
	caller := identity.PrincipalFrom(ctx)
	var (
		wsID       uuid.UUID
		user       store.User
		newSession bool
		token      string
		exp        time.Time
	)
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		inv, err := openInvitation(ctx, q, req.Token)
		if err != nil {
			return err
		}
		wsID = inv.WorkspaceID
		user, err = q.GetUserByEmail(ctx, inv.Email)
		switch {
		case db.IsNotFound(err):
			name := strings.TrimSpace(req.DisplayName)
			v := httpx.Validation{}
			v.Check(validName(name, 120), "display_name", "must be 1-120 characters")
			if reason := security.ValidatePassword(req.Password, inv.Email); reason != "" {
				v.Add("password", reason)
			}
			if err := v.Err(); err != nil {
				return err
			}
			hash, err := security.HashPassword(ctx, req.Password)
			if err != nil {
				return err
			}
			// Following an e-mailed link proves control of the address.
			ws, err := q.GetWorkspace(ctx, inv.WorkspaceID)
			if err != nil {
				return err
			}
			tz, locale := clientPreferences(r, ws.Timezone, ws.Locale)
			user, err = q.CreateUser(ctx, store.CreateUserParams{Email: inv.Email, PasswordHash: &hash, DisplayName: name, Locale: locale, Timezone: tz, EmailVerifiedAt: ptr(s.now()), PasswordChangedAt: ptr(s.now())})
			if err != nil {
				return err
			}
			if err := q.DeletePendingSignups(ctx, inv.Email); err != nil {
				return err
			}
			newSession = true
		case err != nil:
			return err
		case caller.IsSessionUser() && caller.UserID == user.ID:
			// already signed in as the invited user
		default:
			if user.PasswordHash == nil || req.Password == "" {
				return httpx.Unauthorized("sign_in_required", "sign in as "+inv.Email+" first, then open the invitation link again")
			}
			ok, _, err := security.VerifyPassword(ctx, *user.PasswordHash, req.Password)
			if errors.Is(err, security.ErrBusy) {
				return err
			}
			if !ok {
				return httpx.Validation{"password": "incorrect password for " + inv.Email}.Err()
			}
			newSession = true
		}
		if user.Status != "active" {
			return httpx.Forbidden("account_disabled", "this account is disabled")
		}
		if _, err := q.GetMembership(ctx, store.GetMembershipParams{WorkspaceID: inv.WorkspaceID, UserID: user.ID}); err == nil {
			return httpx.Conflict("already_member", "you are already a member of this workspace")
		} else if !db.IsNotFound(err) {
			return err
		}
		// Following the e-mailed link proves the address of an existing account too.
		if err := q.MarkUserEmailVerified(ctx, user.ID); err != nil {
			return err
		}
		m, err := q.AddMember(ctx, store.AddMemberParams{WorkspaceID: inv.WorkspaceID, UserID: user.ID, RoleID: inv.RoleID, AllBrands: inv.AllBrands, InvitedBy: inv.InvitedBy})
		if err != nil {
			return err
		}
		if !inv.AllBrands {
			// Brands may have been deleted since the invitation was sent; keep only live ones.
			live, err := q.CountBrandsInWorkspace(ctx, store.CountBrandsInWorkspaceParams{WorkspaceID: inv.WorkspaceID, Ids: inv.BrandIds})
			if err != nil {
				return err
			}
			for _, b := range live {
				if err := q.AddMemberBrand(ctx, store.AddMemberBrandParams{MemberID: m.ID, BrandID: b, WorkspaceID: inv.WorkspaceID}); err != nil {
					return err
				}
			}
		}
		if err := q.MarkInvitationAccepted(ctx, inv.ID); err != nil {
			return err
		}
		if newSession && user.TotpEnabledAt == nil {
			if token, exp, err = s.newSession(ctx, r, q, user.ID, "password", false); err != nil {
				return err
			}
		}
		return s.record(ctx, q, r, audit.Entry{WorkspaceID: &inv.WorkspaceID, Action: "member.join", ActorUserID: &user.ID, TargetType: "member", TargetID: m.ID.String(), Metadata: map[string]any{"invitation_id": inv.ID}})
	})
	if err != nil {
		return err
	}
	if token != "" {
		s.setSessionCookies(w, token, exp)
	}
	httpx.Data(w, http.StatusOK, map[string]any{"workspace_id": wsID, "mfa_required": newSession && user.TotpEnabledAt != nil})
	return nil
}
