package workspace

import (
	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
)

// Routes mounts /workspaces and every workspace-scoped resource. The caller must already require an authenticated user.
func (s *Service) Routes(r chi.Router) {
	r.Get("/permissions", httpx.Handle(s.handleListPermissions))
	r.Get("/workspaces", httpx.Handle(s.handleListWorkspaces))
	r.With(RequireSession).Post("/workspaces", httpx.Handle(s.handleCreateWorkspace))
	r.Route("/workspaces/{workspaceID}", func(r chi.Router) {
		r.Use(s.Resolve)
		r.With(Require(rbac.PermWorkspaceRead)).Get("/", httpx.Handle(s.handleGetWorkspace))
		r.With(Require(rbac.PermWorkspaceManage)).Patch("/", httpx.Handle(s.handleUpdateWorkspace))

		r.With(Require(rbac.PermBrandsRead)).Get("/brands", httpx.Handle(s.handleListBrands))
		r.With(Require(rbac.PermBrandsManage)).Post("/brands", httpx.Handle(s.handleCreateBrand))
		r.Route("/brands/{brandID}", func(r chi.Router) {
			r.With(Require(rbac.PermBrandsRead)).Get("/", httpx.Handle(s.handleGetBrand))
			r.With(Require(rbac.PermBrandsManage)).Patch("/", httpx.Handle(s.handleUpdateBrand))
			r.With(Require(rbac.PermBrandsManage)).Delete("/", httpx.Handle(s.handleDeleteBrand))
			r.With(Require(rbac.PermBrandsRead)).Get("/websites", httpx.Handle(s.handleListWebsites))
			r.With(Require(rbac.PermWebsitesManage)).Post("/websites", httpx.Handle(s.handleCreateWebsite))
			r.With(Require(rbac.PermWebsitesManage)).Patch("/websites/{websiteID}", httpx.Handle(s.handleUpdateWebsite))
			r.With(Require(rbac.PermWebsitesManage)).Delete("/websites/{websiteID}", httpx.Handle(s.handleDeleteWebsite))
		})

		r.Group(func(r chi.Router) {
			r.Use(RequireSession)
			r.With(Require(rbac.PermMembersRead)).Get("/members", httpx.Handle(s.handleListMembers))
			r.With(Require(rbac.PermMembersManage)).Patch("/members/{memberID}", httpx.Handle(s.handleUpdateMember))
			r.With(Require(rbac.PermMembersManage)).Delete("/members/{memberID}", httpx.Handle(s.handleRemoveMember))
			r.With(Require(rbac.PermMembersManage)).Get("/invitations", httpx.Handle(s.handleListInvitations))
			r.With(Require(rbac.PermMembersManage)).Post("/invitations", httpx.Handle(s.handleCreateInvitation))
			r.With(Require(rbac.PermMembersManage)).Delete("/invitations/{invitationID}", httpx.Handle(s.handleRevokeInvitation))
			r.With(Require(rbac.PermMembersRead)).Get("/roles", httpx.Handle(s.handleListRoles))
			r.With(Require(rbac.PermRolesManage)).Post("/roles", httpx.Handle(s.handleCreateRole))
			r.With(Require(rbac.PermRolesManage)).Patch("/roles/{roleID}", httpx.Handle(s.handleUpdateRole))
			r.With(Require(rbac.PermRolesManage)).Delete("/roles/{roleID}", httpx.Handle(s.handleDeleteRole))
			r.With(Require(rbac.PermApiKeysManage)).Get("/api-keys", httpx.Handle(s.handleListAPIKeys))
			r.With(Require(rbac.PermApiKeysManage)).Post("/api-keys", httpx.Handle(s.handleCreateAPIKey))
			r.With(Require(rbac.PermApiKeysManage)).Delete("/api-keys/{keyID}", httpx.Handle(s.handleRevokeAPIKey))
		})

		r.With(Require(rbac.PermAuditRead)).Get("/audit-logs", httpx.Handle(s.handleListAuditLogs))

		// Other modules (posts, media, social accounts, approvals, notifications ...) mount their workspace-scoped
		// routes here so they run behind the same Resolve middleware.
		if s.Extra != nil {
			s.Extra(r)
		}
	})
}
