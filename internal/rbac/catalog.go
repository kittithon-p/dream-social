// Package rbac defines the permission catalog, the system roles and the workspace access model.
// The catalog mirrors migration 00002_rbac_seed.sql; TestCatalogMatchesDatabase keeps them in sync.
package rbac

// Permission keys. Handlers must reference these constants, never string literals.
const (
	PermWorkspaceRead        = "workspace.read"
	PermWorkspaceManage      = "workspace.manage"
	PermWorkspaceDelete      = "workspace.delete"
	PermMembersRead          = "members.read"
	PermMembersManage        = "members.manage"
	PermRolesManage          = "roles.manage"
	PermBrandsRead           = "brands.read"
	PermBrandsManage         = "brands.manage"
	PermWebsitesManage       = "websites.manage"
	PermSocialAccountsRead   = "social_accounts.read"
	PermSocialAccountsManage = "social_accounts.manage"
	PermPostsRead            = "posts.read"
	PermPostsDraft           = "posts.draft"
	PermPostsSchedule        = "posts.schedule"
	PermPostsApprove         = "posts.approve"
	PermPostsPublish         = "posts.publish"
	PermPostsDelete          = "posts.delete"
	PermQueueControl         = "queue.control"
	PermMediaRead            = "media.read"
	PermMediaManage          = "media.manage"
	PermCampaignsManage      = "campaigns.manage"
	PermAnalyticsRead        = "analytics.read"
	PermAiUse                = "ai.use"
	PermAutomationRead       = "automation.read"
	PermAutomationManage     = "automation.manage"
	PermIntegrationsManage   = "integrations.manage"
	PermApiKeysManage        = "api_keys.manage"
	PermAuditRead            = "audit.read"
	PermSettingsManage       = "settings.manage"
	PermBillingManage        = "billing.manage"
)

// AllPermissions lists every permission key in catalog order.
var AllPermissions = []string{
	PermWorkspaceRead,
	PermWorkspaceManage,
	PermWorkspaceDelete,
	PermMembersRead,
	PermMembersManage,
	PermRolesManage,
	PermBrandsRead,
	PermBrandsManage,
	PermWebsitesManage,
	PermSocialAccountsRead,
	PermSocialAccountsManage,
	PermPostsRead,
	PermPostsDraft,
	PermPostsSchedule,
	PermPostsApprove,
	PermPostsPublish,
	PermPostsDelete,
	PermQueueControl,
	PermMediaRead,
	PermMediaManage,
	PermCampaignsManage,
	PermAnalyticsRead,
	PermAiUse,
	PermAutomationRead,
	PermAutomationManage,
	PermIntegrationsManage,
	PermApiKeysManage,
	PermAuditRead,
	PermSettingsManage,
	PermBillingManage,
}

// System role keys.
const (
	RoleOwner          = "owner"
	RoleAdmin          = "admin"
	RoleManager        = "manager"
	RoleEditor         = "editor"
	RoleContentCreator = "content_creator"
	RoleReviewer       = "reviewer"
	RoleAnalyst        = "analyst"
	RoleViewer         = "viewer"
	RoleAIAgent        = "ai_agent"
)

// SystemRoles maps each system role key to its permission set (must equal the seed migration).
var SystemRoles = map[string][]string{
	"owner":           {PermWorkspaceRead, PermWorkspaceManage, PermWorkspaceDelete, PermMembersRead, PermMembersManage, PermRolesManage, PermBrandsRead, PermBrandsManage, PermWebsitesManage, PermSocialAccountsRead, PermSocialAccountsManage, PermPostsRead, PermPostsDraft, PermPostsSchedule, PermPostsApprove, PermPostsPublish, PermPostsDelete, PermQueueControl, PermMediaRead, PermMediaManage, PermCampaignsManage, PermAnalyticsRead, PermAiUse, PermAutomationRead, PermAutomationManage, PermIntegrationsManage, PermApiKeysManage, PermAuditRead, PermSettingsManage, PermBillingManage},
	"admin":           {PermWorkspaceRead, PermWorkspaceManage, PermMembersRead, PermMembersManage, PermRolesManage, PermBrandsRead, PermBrandsManage, PermWebsitesManage, PermSocialAccountsRead, PermSocialAccountsManage, PermPostsRead, PermPostsDraft, PermPostsSchedule, PermPostsApprove, PermPostsPublish, PermPostsDelete, PermQueueControl, PermMediaRead, PermMediaManage, PermCampaignsManage, PermAnalyticsRead, PermAiUse, PermAutomationRead, PermAutomationManage, PermIntegrationsManage, PermApiKeysManage, PermAuditRead, PermSettingsManage},
	"manager":         {PermWorkspaceRead, PermMembersRead, PermBrandsRead, PermBrandsManage, PermWebsitesManage, PermSocialAccountsRead, PermSocialAccountsManage, PermPostsRead, PermPostsDraft, PermPostsSchedule, PermPostsApprove, PermPostsPublish, PermPostsDelete, PermQueueControl, PermMediaRead, PermMediaManage, PermCampaignsManage, PermAnalyticsRead, PermAiUse, PermAutomationRead, PermAutomationManage, PermAuditRead},
	"editor":          {PermWorkspaceRead, PermMembersRead, PermBrandsRead, PermSocialAccountsRead, PermPostsRead, PermPostsDraft, PermPostsSchedule, PermPostsDelete, PermMediaRead, PermMediaManage, PermCampaignsManage, PermAnalyticsRead, PermAiUse, PermAutomationRead},
	"content_creator": {PermWorkspaceRead, PermBrandsRead, PermSocialAccountsRead, PermPostsRead, PermPostsDraft, PermMediaRead, PermMediaManage, PermAiUse},
	"reviewer":        {PermWorkspaceRead, PermBrandsRead, PermSocialAccountsRead, PermPostsRead, PermPostsApprove, PermMediaRead, PermAnalyticsRead},
	"analyst":         {PermWorkspaceRead, PermBrandsRead, PermSocialAccountsRead, PermPostsRead, PermMediaRead, PermAnalyticsRead},
	"viewer":          {PermWorkspaceRead, PermBrandsRead, PermSocialAccountsRead, PermPostsRead, PermMediaRead},
	"ai_agent":        {PermWorkspaceRead, PermBrandsRead, PermSocialAccountsRead, PermPostsRead, PermPostsDraft, PermMediaRead, PermMediaManage, PermAnalyticsRead, PermAiUse, PermAutomationRead},
}

// IsKnown reports whether key is in the catalog.
func IsKnown(key string) bool {
	for _, p := range AllPermissions {
		if p == key {
			return true
		}
	}
	return false
}
