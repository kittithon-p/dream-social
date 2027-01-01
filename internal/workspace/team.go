package workspace

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/auth"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// MemberDTO is the API view of a workspace member.
type MemberDTO struct {
	ID          uuid.UUID   `json:"id"`
	UserID      uuid.UUID   `json:"user_id"`
	Email       string      `json:"email"`
	DisplayName string      `json:"display_name"`
	RoleID      uuid.UUID   `json:"role_id"`
	RoleKey     string      `json:"role_key"`
	RoleName    string      `json:"role_name"`
	AllBrands   bool        `json:"all_brands"`
	BrandIDs    []uuid.UUID `json:"brand_ids"`
	Status      string      `json:"status"`
	TOTPEnabled bool        `json:"totp_enabled"`
	LastLoginAt *time.Time  `json:"last_login_at"`
	CreatedAt   time.Time   `json:"created_at"`
}

func (s *Service) handleListMembers(w http.ResponseWriter, r *http.Request) error {
	a := identity.AccessFrom(r.Context())
	rows, err := s.q().ListMembers(r.Context(), a.WorkspaceID)
	if err != nil {
		return err
	}
	out := make([]MemberDTO, 0, len(rows))
	for _, m := range rows {
		out = append(out, MemberDTO{ID: m.ID, UserID: m.UserID, Email: m.Email, DisplayName: m.DisplayName, RoleID: m.RoleID, RoleKey: m.RoleKey, RoleName: m.RoleName,
			AllBrands: m.AllBrands, BrandIDs: m.BrandIds, Status: m.Status, TOTPEnabled: m.TotpEnabledAt != nil, LastLoginAt: m.LastLoginAt, CreatedAt: m.CreatedAt})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type updateMemberRequest struct {
	RoleID    *uuid.UUID   `json:"role_id"`
	AllBrands *bool        `json:"all_brands"`
	BrandIDs  *[]uuid.UUID `json:"brand_ids"`
	Status    *string      `json:"status"`
}

// assignableRole loads a role visible in the workspace and refuses roles that would grant more than the caller holds
// (owners hold everything, so only they can create other owners).
func assignableRole(r *http.Request, q *store.Queries, a *rbac.Access, roleID uuid.UUID) (store.Role, error) {
	role, err := q.GetRoleForWorkspace(r.Context(), store.GetRoleForWorkspaceParams{ID: roleID, WorkspaceID: &a.WorkspaceID})
	if db.IsNotFound(err) {
		return role, httpx.Validation{"role_id": "unknown role"}.Err()
	}
	if err != nil {
		return role, err
	}
	perms, err := q.ListRolePermissionKeys(r.Context(), role.ID)
	if err != nil {
		return role, err
	}
	if !a.Covers(perms) {
		return role, httpx.Forbidden("role_escalation", "you cannot assign a role with permissions you do not have")
	}
	return role, nil
}

// validBrandIDs checks that every id is a live brand of the workspace and that the caller may see it.
func validBrandIDs(r *http.Request, q *store.Queries, a *rbac.Access, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 200 {
		return httpx.Validation{"brand_ids": "max 200 brands"}.Err()
	}
	live, err := q.CountBrandsInWorkspace(r.Context(), store.CountBrandsInWorkspaceParams{WorkspaceID: a.WorkspaceID, Ids: ids})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !slices.Contains(live, id) || !a.CanAccessBrand(id) {
			return httpx.Validation{"brand_ids": "contains an unknown brand"}.Err()
		}
	}
	return nil
}

// lockMembers makes changes of the members of the workspace one at a time, until the transaction ends: a change of role
// would otherwise write back a status that a suspension just replaced, and two owners acting on each other would both
// pass the last-owner check. The change waited for may have removed, suspended or limited the caller, so it returns
// their access as it is now. Only updating and removing a member take this lock, and they take it first.
func (s *Service) lockMembers(r *http.Request, q *store.Queries) (*rbac.Access, error) {
	ctx := r.Context()
	workspaceID := identity.AccessFrom(ctx).WorkspaceID
	if err := q.LockMemberChanges(ctx, workspaceID); err != nil {
		return nil, err
	}
	a, err := s.memberAccess(r, q, workspaceID, identity.PrincipalFrom(ctx).UserID)
	if err != nil {
		return nil, err
	}
	if !a.Has(rbac.PermMembersManage) {
		return nil, forbidden(rbac.PermMembersManage)
	}
	if !a.AllBrands {
		return nil, httpx.Forbidden("brand_scope", "members limited to specific brands cannot manage the team")
	}
	return a, nil
}

func (s *Service) handleUpdateMember(w http.ResponseWriter, r *http.Request) error {
	var req updateMemberRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	memberID, ok := urlUUID(r, "memberID")
	if !ok {
		return httpx.NotFound("member not found")
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		a, err := s.lockMembers(r, q)
		if err != nil {
			return err
		}
		m, err := q.GetMember(ctx, store.GetMemberParams{WorkspaceID: a.WorkspaceID, ID: memberID})
		if db.IsNotFound(err) {
			return httpx.NotFound("member not found")
		}
		if err != nil {
			return err
		}
		// Changing someone who holds more power than you would be an escalation path too.
		curPerms, err := q.ListRolePermissionKeys(ctx, m.RoleID)
		if err != nil {
			return err
		}
		if !a.Covers(curPerms) {
			return httpx.Forbidden("role_escalation", "you cannot change a member who has permissions you do not have")
		}
		arg := store.UpdateMemberParams{WorkspaceID: a.WorkspaceID, ID: m.ID, RoleID: m.RoleID, AllBrands: m.AllBrands, Status: m.Status}
		if req.RoleID != nil {
			role, err := assignableRole(r, q, a, *req.RoleID)
			if err != nil {
				return err
			}
			arg.RoleID = role.ID
		}
		if req.AllBrands != nil {
			arg.AllBrands = *req.AllBrands
		}
		if req.Status != nil {
			if *req.Status != "active" && *req.Status != "suspended" {
				return httpx.Validation{"status": "must be active or suspended"}.Err()
			}
			arg.Status = *req.Status
		}
		if m.UserID == p.UserID && (arg.Status != "active" || arg.RoleID != m.RoleID) {
			return httpx.Conflict("self_change", "you cannot change your own role or suspend yourself")
		}
		if arg.Status == "active" && m.Status != "active" {
			if err := s.Plans.Check(ctx, q, a.WorkspaceID, plans.Members, 1); err != nil {
				return err
			}
		}
		updated, err := q.UpdateMember(ctx, arg)
		if err != nil {
			return err
		}
		cancelled := 0
		suspended := arg.Status == "suspended" && m.Status != "suspended"
		if suspended {
			if _, err := oauthserver.RevokeForMembership(ctx, q, a.WorkspaceID, m.UserID, "member_suspended"); err != nil {
				return err
			}
			if cancelled, err = revokeSentInvitations(ctx, q, r.UserAgent(), a.WorkspaceID, m.UserID, "member_suspended"); err != nil {
				return err
			}
		}
		if owners, err := q.CountOwners(ctx, a.WorkspaceID); err != nil {
			return err
		} else if owners == 0 {
			return httpx.Conflict("last_owner", "the workspace must keep at least one active owner")
		}
		if req.BrandIDs != nil || (req.AllBrands != nil && *req.AllBrands) {
			ids := []uuid.UUID{}
			if req.BrandIDs != nil && !arg.AllBrands {
				ids = *req.BrandIDs
			}
			if err := validBrandIDs(r, q, a, ids); err != nil {
				return err
			}
			if err := q.ClearMemberBrands(ctx, m.ID); err != nil {
				return err
			}
			for _, b := range ids {
				if err := q.AddMemberBrand(ctx, store.AddMemberBrandParams{MemberID: m.ID, BrandID: b, WorkspaceID: a.WorkspaceID}); err != nil {
					return err
				}
			}
		}
		// A lower role or fewer brands may leave some of their open invitations beyond what they may give now.
		if !suspended {
			if cancelled, err = cancelInvitationsBeyondAccess(ctx, q, r.UserAgent(), store.LockOpenInvitationsParams{WorkspaceID: a.WorkspaceID, SenderID: &m.UserID}, "member_changed"); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "member.update", TargetType: "member", TargetID: m.ID.String(),
			Metadata: map[string]any{"email": m.Email, "role_id": updated.RoleID, "status": updated.Status, "all_brands": updated.AllBrands}}); err != nil {
			return err
		}
		// Nothing to tell when no invitation was cancelled.
		if cancelled == 0 {
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
		httpx.Data(w, http.StatusOK, map[string]int{"cancelled_invitations": cancelled})
		return nil
	})
}

func (s *Service) handleRemoveMember(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.PrincipalFrom(ctx)
	memberID, ok := urlUUID(r, "memberID")
	if !ok {
		return httpx.NotFound("member not found")
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		a, err := s.lockMembers(r, q)
		if err != nil {
			return err
		}
		m, err := q.GetMember(ctx, store.GetMemberParams{WorkspaceID: a.WorkspaceID, ID: memberID})
		if db.IsNotFound(err) {
			return httpx.NotFound("member not found")
		}
		if err != nil {
			return err
		}
		if m.UserID == p.UserID {
			return httpx.Conflict("self_change", "you cannot remove yourself")
		}
		perms, err := q.ListRolePermissionKeys(ctx, m.RoleID)
		if err != nil {
			return err
		}
		if !a.Covers(perms) {
			return httpx.Forbidden("role_escalation", "you cannot remove a member who has permissions you do not have")
		}
		if _, err := q.RemoveMember(ctx, store.RemoveMemberParams{WorkspaceID: a.WorkspaceID, ID: m.ID}); err != nil {
			return err
		}
		if _, err := oauthserver.RevokeForMembership(ctx, q, a.WorkspaceID, m.UserID, "member_removed"); err != nil {
			return err
		}
		if _, err := revokeSentInvitations(ctx, q, r.UserAgent(), a.WorkspaceID, m.UserID, "member_removed"); err != nil {
			return err
		}
		if owners, err := q.CountOwners(ctx, a.WorkspaceID); err != nil {
			return err
		} else if owners == 0 {
			return httpx.Conflict("last_owner", "the workspace must keep at least one active owner")
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "member.remove", TargetType: "member", TargetID: m.ID.String(), Metadata: map[string]any{"email": m.Email}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// revokeSentInvitations cancels the open invitations of a member who loses access: one of them could otherwise let the
// person back in through another address. Call it after the membership was changed, in the same transaction. It returns
// how many were cancelled.
func revokeSentInvitations(ctx context.Context, q *store.Queries, userAgent string, workspaceID, userID uuid.UUID, reason string) (int, error) {
	ids, err := q.RevokeInvitationsBySender(ctx, store.RevokeInvitationsBySenderParams{WorkspaceID: workspaceID, UserID: userID})
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := recordCancelled(ctx, q, userAgent, workspaceID, id, reason); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// cancelInvitationsBeyondAccess cancels, among the open invitations picked by which, those whose sender could not send
// them any more. Call it after a member or a role was changed, in the same transaction. It returns how many were
// cancelled.
func cancelInvitationsBeyondAccess(ctx context.Context, q *store.Queries, userAgent string, which store.LockOpenInvitationsParams, reason string) (int, error) {
	open, err := q.LockOpenInvitations(ctx, which)
	if err != nil {
		return 0, err
	}
	cancelled := 0
	for _, inv := range open {
		ok, err := auth.SenderMayStillGive(ctx, q, inv)
		if err != nil {
			return 0, err
		}
		if ok {
			continue
		}
		if _, err := q.RevokeInvitation(ctx, store.RevokeInvitationParams{WorkspaceID: inv.WorkspaceID, ID: inv.ID}); err != nil {
			return 0, err
		}
		if err := recordCancelled(ctx, q, userAgent, inv.WorkspaceID, inv.ID, reason); err != nil {
			return 0, err
		}
		cancelled++
	}
	return cancelled, nil
}

// recordCancelled logs an invitation that a change of its sender cancelled.
func recordCancelled(ctx context.Context, q *store.Queries, userAgent string, workspaceID, id uuid.UUID, reason string) error {
	return audit.Record(ctx, q, userAgent, audit.Entry{WorkspaceID: &workspaceID, Action: "invitation.revoke", TargetType: "invitation", TargetID: id.String(),
		Metadata: map[string]any{"reason": reason}})
}

// InvitationDTO is the API view of an open invitation (the token itself is only ever e-mailed).
type InvitationDTO struct {
	ID        uuid.UUID   `json:"id"`
	Email     string      `json:"email"`
	RoleID    uuid.UUID   `json:"role_id"`
	RoleKey   string      `json:"role_key"`
	RoleName  string      `json:"role_name"`
	AllBrands bool        `json:"all_brands"`
	BrandIDs  []uuid.UUID `json:"brand_ids"`
	ExpiresAt time.Time   `json:"expires_at"`
	CreatedAt time.Time   `json:"created_at"`
}

func (s *Service) handleListInvitations(w http.ResponseWriter, r *http.Request) error {
	a := identity.AccessFrom(r.Context())
	rows, err := s.q().ListOpenInvitations(r.Context(), a.WorkspaceID)
	if err != nil {
		return err
	}
	out := make([]InvitationDTO, 0, len(rows))
	for _, i := range rows {
		out = append(out, InvitationDTO{ID: i.ID, Email: i.Email, RoleID: i.RoleID, RoleKey: i.RoleKey, RoleName: i.RoleName, AllBrands: i.AllBrands, BrandIDs: i.BrandIds, ExpiresAt: i.ExpiresAt, CreatedAt: i.CreatedAt})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type createInvitationRequest struct {
	Email     string      `json:"email"`
	RoleID    uuid.UUID   `json:"role_id"`
	AllBrands bool        `json:"all_brands"`
	BrandIDs  []uuid.UUID `json:"brand_ids"`
}

func (s *Service) handleCreateInvitation(w http.ResponseWriter, r *http.Request) error {
	var req createInvitationRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	email := auth.NormalizeEmail(req.Email)
	if email == "" {
		return httpx.Validation{"email": "must be a valid e-mail address"}.Err()
	}
	if !a.AllBrands && req.AllBrands {
		return httpx.Forbidden("brand_scope", "you can only invite members to brands you can access")
	}
	if req.AllBrands || req.BrandIDs == nil {
		req.BrandIDs = []uuid.UUID{}
	}
	if !req.AllBrands && len(req.BrandIDs) == 0 {
		return httpx.Validation{"brand_ids": "select at least one brand or enable all_brands"}.Err()
	}
	token := security.RandomToken(32)
	var inv store.Invitation
	var roleKey, roleName string
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		role, err := assignableRole(r, q, a, req.RoleID)
		if err != nil {
			return err
		}
		roleKey, roleName = role.Key, role.Name
		if err := validBrandIDs(r, q, a, req.BrandIDs); err != nil {
			return err
		}
		if u, err := q.GetUserByEmail(ctx, email); err == nil {
			if _, err := q.GetMembership(ctx, store.GetMembershipParams{WorkspaceID: a.WorkspaceID, UserID: u.ID}); err == nil {
				return httpx.Conflict("already_member", "this person is already a member")
			}
		}
		ws, err := q.GetWorkspace(ctx, a.WorkspaceID)
		if err != nil {
			return err
		}
		if err := reserveInvitation(ctx, q, p.UserID, a.WorkspaceID, email); err != nil {
			return err
		}
		if err := s.Plans.Check(ctx, q, a.WorkspaceID, plans.Members, 1); err != nil {
			return err
		}
		// A change of the sender cancels the open invitations they may no longer send. These locks, taken after the quota
		// and plan locks (a reactivation takes the plan lock before it writes the row), make a change of their membership,
		// of their role or of the role being given wait for this invitation.
		senderRole, err := q.LockActiveMembership(ctx, store.LockActiveMembershipParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID})
		if db.IsNotFound(err) {
			return errNoWorkspace
		} else if err != nil {
			return err
		}
		if err := q.LockRolesShared(ctx, []uuid.UUID{senderRole, role.ID}); err != nil {
			return err
		}
		// A change made while this request waited for the locks counts, so the sender is read and judged again.
		now, err := s.memberAccess(r, q, a.WorkspaceID, p.UserID)
		if err != nil {
			return err
		}
		if !now.Has(rbac.PermMembersManage) {
			return forbidden(rbac.PermMembersManage)
		}
		if !now.AllBrands && req.AllBrands {
			return httpx.Forbidden("brand_scope", "you can only invite members to brands you can access")
		}
		if _, err := assignableRole(r, q, now, role.ID); err != nil {
			return err
		}
		if err := validBrandIDs(r, q, now, req.BrandIDs); err != nil {
			return err
		}
		inv, err = q.CreateInvitation(ctx, store.CreateInvitationParams{WorkspaceID: a.WorkspaceID, Email: email, RoleID: role.ID, AllBrands: req.AllBrands, BrandIds: req.BrandIDs,
			TokenHash: security.HashToken(token), InvitedBy: &p.UserID, ExpiresAt: time.Now().Add(auth.InvitationTTL)})
		if db.IsUniqueViolation(err, "invitations_open_email_key") {
			return httpx.Conflict("invitation_exists", "an open invitation for this e-mail already exists; revoke it first")
		}
		if err != nil {
			return err
		}
		link := strings.TrimRight(s.AppURL, "/") + "/invite?token=" + url.QueryEscape(token)
		subject, body := mail.Invitation(ws.Locale, p.DisplayName, ws.Name, role.Name, link, auth.InvitationTTL)
		if err := outbox.EnqueueEmail(ctx, q, s.Keys, &a.WorkspaceID, mail.Message{To: email, Subject: subject, Body: body}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "invitation.create", TargetType: "invitation", TargetID: inv.ID.String(), Metadata: map[string]any{"email": email, "role": role.Key}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, InvitationDTO{ID: inv.ID, Email: inv.Email, RoleID: inv.RoleID, RoleKey: roleKey, RoleName: roleName, AllBrands: inv.AllBrands, BrandIDs: inv.BrandIds, ExpiresAt: inv.ExpiresAt, CreatedAt: inv.CreatedAt})
	return nil
}

func (s *Service) handleRevokeInvitation(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, ok := urlUUID(r, "invitationID")
	if !ok {
		return httpx.NotFound("invitation not found")
	}
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		n, err := q.RevokeInvitation(ctx, store.RevokeInvitationParams{WorkspaceID: a.WorkspaceID, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("invitation not found")
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "invitation.revoke", TargetType: "invitation", TargetID: id.String()}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
