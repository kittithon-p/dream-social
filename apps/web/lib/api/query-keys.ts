/** Centralised TanStack Query keys so invalidation stays consistent. */
export const queryKeys = {
  me: ['me'] as const,
  authConfig: ['auth', 'config'] as const,
  invitationLookup: (token: string) => ['invitations', 'lookup', token] as const,
  permissions: ['permissions'] as const,
  sessions: ['me', 'sessions'] as const,
  workspace: (workspaceId: string) => ['workspaces', workspaceId] as const,
  brands: (workspaceId: string) => ['workspaces', workspaceId, 'brands'] as const,
  brand: (workspaceId: string, brandId: string) => ['workspaces', workspaceId, 'brands', brandId] as const,
  websites: (workspaceId: string, brandId: string) => ['workspaces', workspaceId, 'brands', brandId, 'websites'] as const,
  members: (workspaceId: string) => ['workspaces', workspaceId, 'members'] as const,
  invitations: (workspaceId: string) => ['workspaces', workspaceId, 'invitations'] as const,
  roles: (workspaceId: string) => ['workspaces', workspaceId, 'roles'] as const,
  apiKeys: (workspaceId: string) => ['workspaces', workspaceId, 'api-keys'] as const,
  audit: (workspaceId: string, action: string) => ['workspaces', workspaceId, 'audit', action] as const,
}
