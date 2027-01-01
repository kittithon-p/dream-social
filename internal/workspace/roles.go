package workspace

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
)

// RoleDTO is the API view of a role with its permission keys.
type RoleDTO struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system"`
	Permissions []string  `json:"permissions"`
	// CancelledInvitations counts the open invitations a change of the role cancelled; left out when there are none.
	CancelledInvitations int `json:"cancelled_invitations,omitempty"`
}

var roleKeyRe = regexp.MustCompile(`^[a-z0-9_]{2,40}$`)

func (s *Service) handleListRoles(w http.ResponseWriter, r *http.Request) error {
	a := identity.AccessFrom(r.Context())
	rows, err := s.q().ListRolesForWorkspace(r.Context(), &a.WorkspaceID)
	if err != nil {
		return err
	}
	out := make([]RoleDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, RoleDTO{ID: row.ID, Key: row.Key, Name: row.Name, Description: roleDescription(row.Key, row.Description, row.IsSystem), IsSystem: row.IsSystem, Permissions: row.PermissionKeys})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type roleRequest struct {
	Key         string    `json:"key"`
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Permissions *[]string `json:"permissions"`
}

func validatePermissions(a *rbac.Access, perms []string) error {
	if len(perms) == 0 {
		return httpx.Validation{"permissions": "select at least one permission"}.Err()
	}
	for _, p := range perms {
		if !rbac.IsKnown(p) {
			return httpx.Validation{"permissions": "unknown permission " + p}.Err()
		}
	}
	if !a.Covers(perms) {
		return httpx.Forbidden("role_escalation", "a custom role cannot include permissions you do not have")
	}
	return nil
}

func setRolePermissions(r *http.Request, q *store.Queries, roleID uuid.UUID, perms []string) error {
	if err := q.ClearRolePermissions(r.Context(), roleID); err != nil {
		return err
	}
	slices.Sort(perms)
	for _, p := range slices.Compact(perms) {
		if err := q.AddRolePermission(r.Context(), store.AddRolePermissionParams{RoleID: roleID, PermissionKey: p}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) handleCreateRole(w http.ResponseWriter, r *http.Request) error {
	var req roleRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	name, desc, perms := "", "", []string{}
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	if req.Permissions != nil {
		perms = *req.Permissions
	}
	v := httpx.Validation{}
	v.Check(roleKeyRe.MatchString(req.Key), "key", "2-40 lowercase letters, digits or underscores")
	v.Check(rbac.SystemRoles[req.Key] == nil, "key", "reserved for a system role")
	v.Check(validText(name, 1, 80), "name", "must be 1-80 characters")
	v.Check(validText(desc, 0, 500), "description", "max 500 characters")
	if err := v.Err(); err != nil {
		return err
	}
	if err := validatePermissions(a, perms); err != nil {
		return err
	}
	var role store.Role
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		var err error
		role, err = q.CreateRole(ctx, store.CreateRoleParams{WorkspaceID: &a.WorkspaceID, Key: req.Key, Name: name, Description: desc})
		if db.IsUniqueViolation(err, "") {
			return httpx.Validation{"key": "already exists"}.Err()
		}
		if err != nil {
			return err
		}
		if err := setRolePermissions(r, q, role.ID, perms); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "role.create", TargetType: "role", TargetID: role.ID.String(), Metadata: map[string]any{"key": role.Key, "permissions": perms}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusCreated, RoleDTO{ID: role.ID, Key: role.Key, Name: role.Name, Description: role.Description, Permissions: perms})
	return nil
}

func (s *Service) loadCustomRole(r *http.Request, q *store.Queries, a *rbac.Access) (store.Role, error) {
	id, ok := urlUUID(r, "roleID")
	if !ok {
		return store.Role{}, httpx.NotFound("role not found")
	}
	role, err := q.GetRoleForWorkspace(r.Context(), store.GetRoleForWorkspaceParams{ID: id, WorkspaceID: &a.WorkspaceID})
	if db.IsNotFound(err) {
		return role, httpx.NotFound("role not found")
	}
	if err != nil {
		return role, err
	}
	if role.IsSystem {
		return role, httpx.Forbidden("system_role", "system roles cannot be changed; create a custom role instead")
	}
	return role, nil
}

func (s *Service) handleUpdateRole(w http.ResponseWriter, r *http.Request) error {
	var req roleRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	var out RoleDTO
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// One at a time with changes of members, which judge open invitations by the permissions of roles too. The change
		// waited for may have taken the right from the caller.
		wsID := identity.AccessFrom(ctx).WorkspaceID
		if err := q.LockMemberChanges(ctx, wsID); err != nil {
			return err
		}
		a, err := s.memberAccess(r, q, wsID, identity.PrincipalFrom(ctx).UserID)
		if err != nil {
			return err
		}
		if !a.Has(rbac.PermRolesManage) {
			return forbidden(rbac.PermRolesManage)
		}
		role, err := s.loadCustomRole(r, q, a)
		if err != nil {
			return err
		}
		current, err := q.ListRolePermissionKeys(ctx, role.ID)
		if err != nil {
			return err
		}
		if !a.Covers(current) {
			return httpx.Forbidden("role_escalation", "you cannot edit a role with permissions you do not have")
		}
		name, desc := role.Name, role.Description
		if req.Name != nil {
			name = strings.TrimSpace(*req.Name)
		}
		if req.Description != nil {
			desc = strings.TrimSpace(*req.Description)
		}
		v := httpx.Validation{}
		v.Check(req.Key == "" || req.Key == role.Key, "key", "cannot be changed")
		v.Check(validText(name, 1, 80), "name", "must be 1-80 characters")
		v.Check(validText(desc, 0, 500), "description", "max 500 characters")
		if err := v.Err(); err != nil {
			return err
		}
		if role, err = q.UpdateRole(ctx, store.UpdateRoleParams{ID: role.ID, WorkspaceID: &a.WorkspaceID, Name: name, Description: desc}); err != nil {
			return err
		}
		perms := current
		if req.Permissions != nil {
			perms = *req.Permissions
			if err := validatePermissions(a, perms); err != nil {
				return err
			}
			if err := setRolePermissions(r, q, role.ID, perms); err != nil {
				return err
			}
		}
		// Its holders may be able to give less now, and an invitation giving it may be more than its sender may give.
		cancelled, err := cancelInvitationsBeyondAccess(ctx, q, r.UserAgent(), store.LockOpenInvitationsParams{WorkspaceID: a.WorkspaceID, RoleID: &role.ID}, "role_changed")
		if err != nil {
			return err
		}
		out = RoleDTO{ID: role.ID, Key: role.Key, Name: role.Name, Description: role.Description, Permissions: perms, CancelledInvitations: cancelled}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "role.update", TargetType: "role", TargetID: role.ID.String(), Metadata: map[string]any{"permissions": perms}})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleDeleteRole(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// One at a time with changes of members, which give roles out.
		if err := q.LockMemberChanges(ctx, a.WorkspaceID); err != nil {
			return err
		}
		role, err := s.loadCustomRole(r, q, a)
		if err != nil {
			return err
		}
		if err := q.LockRole(ctx, role.ID); err != nil {
			return err
		}
		if n, err := q.CountRoleMembers(ctx, role.ID); err != nil {
			return err
		} else if n > 0 {
			return httpx.Conflict("role_in_use", "reassign the members who use this role before deleting it")
		}
		// The database would delete the invitations with the role, and their links would stop working without a word.
		if n, err := q.CountRoleInvitations(ctx, role.ID); err != nil {
			return err
		} else if n > 0 {
			return httpx.Conflict("role_in_use", "revoke the open invitations that give this role before deleting it")
		}
		if _, err := q.DeleteRole(ctx, store.DeleteRoleParams{ID: role.ID, WorkspaceID: &a.WorkspaceID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "role.delete", TargetType: "role", TargetID: role.ID.String(), Metadata: map[string]any{"key": role.Key}}); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// roleDescription gives the built-in roles their English text (clients translate by role key); custom roles keep what
// their author wrote.
func roleDescription(key, stored string, system bool) string {
	if system {
		return locales.English("systemRoles", key, nil)
	}
	return stored
}
