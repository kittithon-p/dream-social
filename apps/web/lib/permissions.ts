/** Permission keys defined by the backend RBAC catalog (db/migrations/00002_rbac_seed.sql). */
export const PERMISSIONS = [
  'workspace.read',
  'workspace.manage',
  'workspace.delete',
  'members.read',
  'members.manage',
  'roles.manage',
  'brands.read',
  'brands.manage',
  'websites.manage',
  'social_accounts.read',
  'social_accounts.manage',
  'posts.read',
  'posts.draft',
  'posts.schedule',
  'posts.approve',
  'posts.publish',
  'posts.delete',
  'queue.control',
  'media.read',
  'media.manage',
  'campaigns.manage',
  'analytics.read',
  'ai.use',
  'automation.read',
  'automation.manage',
  'integrations.manage',
  'api_keys.manage',
  'audit.read',
  'settings.manage',
  'billing.manage',
] as const

export type PermissionKey = (typeof PERMISSIONS)[number]

/** Scopes an AI-agent API key may never hold (backend rule: AI cannot approve or publish). */
export const AI_AGENT_FORBIDDEN_SCOPES: readonly string[] = ['posts.approve', 'posts.publish']

/** Minimal view of a caller's effective access, as returned by GET /workspaces/{id}. */
export interface AccessLike {
  permissions: readonly string[]
  all_brands: boolean
  brand_ids: readonly string[]
}

/**
 * Whether the caller's permissions are known. "No access" may only be shown once they are: an empty permission list
 * from a request that has not answered (or failed) says nothing about what the person may do.
 */
export function accessState(query: { data: unknown; isError: boolean }): 'loading' | 'error' | 'ready' {
  if (query.data !== undefined) return 'ready'
  return query.isError ? 'error' : 'loading'
}

export function hasPermission(access: AccessLike | null | undefined, permission: string): boolean {
  if (!access) return false
  return access.permissions.includes(permission)
}

export function hasAnyPermission(access: AccessLike | null | undefined, permissions: readonly string[]): boolean {
  return permissions.some((permission) => hasPermission(access, permission))
}

export function hasAllPermissions(access: AccessLike | null | undefined, permissions: readonly string[]): boolean {
  return permissions.every((permission) => hasPermission(access, permission))
}

export function canAccessBrand(access: AccessLike | null | undefined, brandId: string): boolean {
  if (!access) return false
  return access.all_brands || access.brand_ids.includes(brandId)
}

/** Permissions the caller may grant to others (a caller can never grant what they do not hold). */
export function grantablePermissions(access: AccessLike | null | undefined, catalog: readonly string[]): Set<string> {
  return new Set(catalog.filter((permission) => hasPermission(access, permission)))
}

/** Scopes selectable for a new API key: within the creator's permissions and, for AI agents, never approve/publish. */
export function selectableScopes(
  access: AccessLike | null | undefined,
  catalog: readonly string[],
  isAiAgent: boolean,
): Set<string> {
  const grantable = grantablePermissions(access, catalog)
  if (isAiAgent) for (const scope of AI_AGENT_FORBIDDEN_SCOPES) grantable.delete(scope)
  return grantable
}

export interface PermissionGroup<T extends { key: string; category: string }> {
  category: string
  permissions: T[]
}

const CATEGORY_ORDER = ['workspace', 'team', 'brand', 'social', 'posts', 'media', 'analytics', 'ai', 'automation', 'integrations', 'security']

/** Groups the permission catalog by category in a stable, human-friendly order. */
export function groupPermissions<T extends { key: string; category: string }>(catalog: readonly T[]): PermissionGroup<T>[] {
  const groups = new Map<string, T[]>()
  for (const permission of catalog) {
    const list = groups.get(permission.category) ?? []
    list.push(permission)
    groups.set(permission.category, list)
  }
  const rank = (category: string) => {
    const index = CATEGORY_ORDER.indexOf(category)
    return index === -1 ? CATEGORY_ORDER.length : index
  }
  return Array.from(groups.entries())
    .sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b))
    .map(([category, permissions]) => ({ category, permissions }))
}
