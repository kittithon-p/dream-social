'use client'

import { useInfiniteQuery, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'

import { keepInWorkspace } from './content-hooks'
import { api } from './endpoints'
import {
  apiKeysQuery,
  auditQuery,
  authConfigQuery,
  brandQuery,
  brandsQuery,
  invitationsQuery,
  meQuery,
  membersQuery,
  permissionsQuery,
  rolesQuery,
  sessionsQuery,
  websitesQuery,
  workspaceQuery,
} from './queries'
import { queryKeys } from './query-keys'
import { takeOver } from './query-state'
import type { Me } from './schemas'
import { newDocument } from '@/lib/auth-redirect'
import { announceSession } from '@/lib/session-signal'

/** Every reader of the signed-in person uses this one, because a refetch runs the function of whichever came last. */
export async function fetchMe({ client }: { client: QueryClient }): Promise<Me> {
  const before = client.getQueryData<Me>(queryKeys.me)
  const me = await api.me.get()
  announceSession(me.user.id)
  // Somebody else signed in from another tab: what was loaded for the first person goes.
  if (before && before.user.id !== me.user.id) {
    client.removeQueries({ predicate: (query) => query.queryKey.length !== 1 || query.queryKey[0] !== 'me' })
    newDocument()
  }
  return me
}

export function useMe(options: { skipAuthRedirect?: boolean } = {}) {
  return useQuery({
    ...meQuery(),
    queryFn: fetchMe,
    meta: { skipAuthRedirect: options.skipAuthRedirect ?? true },
  })
}

/**
 * Takes over what a change of the signed-in person was about, and only that: the rest of its answer is as old as the
 * request, and would put back what was changed meanwhile, hiding codes that are shown only once.
 */
export function useSetUser() {
  const queryClient = useQueryClient()
  return async (patch: Partial<Me['user']>) => {
    await takeOver<Me>(queryClient, queryKeys.me, (previous) => (previous ? { ...previous, user: { ...previous.user, ...patch } } : previous))
  }
}

export function useAuthConfig() {
  return useQuery({ ...authConfigQuery(), meta: { skipAuthRedirect: true } })
}

export function useWorkspaceDetail(workspaceId: string | null) {
  return useQuery({ ...workspaceQuery(workspaceId ?? 'none'), enabled: workspaceId !== null })
}

export function usePermissionCatalog() {
  return useQuery(permissionsQuery())
}

export function useBrands(workspaceId: string | null, enabled = true) {
  return useQuery({ ...brandsQuery(workspaceId ?? 'none'), enabled: workspaceId !== null && enabled })
}

export function useBrand(workspaceId: string | null, brandId: string) {
  return useQuery({ ...brandQuery(workspaceId ?? 'none', brandId), enabled: workspaceId !== null })
}

export function useWebsites(workspaceId: string | null, brandId: string | null) {
  return useQuery({ ...websitesQuery(workspaceId ?? 'none', brandId ?? 'none'), enabled: workspaceId !== null && brandId !== null })
}

export function useMembers(workspaceId: string | null, enabled = true) {
  return useQuery({ ...membersQuery(workspaceId ?? 'none'), enabled: workspaceId !== null && enabled })
}

export function useInvitations(workspaceId: string | null, enabled = true) {
  return useQuery({ ...invitationsQuery(workspaceId ?? 'none'), enabled: workspaceId !== null && enabled })
}

export function useRoles(workspaceId: string | null, enabled = true) {
  return useQuery({ ...rolesQuery(workspaceId ?? 'none'), enabled: workspaceId !== null && enabled })
}

export function useApiKeys(workspaceId: string | null, enabled = true) {
  return useQuery({ ...apiKeysQuery(workspaceId ?? 'none'), enabled: workspaceId !== null && enabled })
}

export function useSessions() {
  return useQuery(sessionsQuery())
}

export function useAuditLogs(workspaceId: string | null, action: string, options: { enabled?: boolean; limit?: number; keep?: boolean } = {}) {
  return useInfiniteQuery({
    ...auditQuery(workspaceId ?? 'none', action, options.limit ?? 50),
    enabled: workspaceId !== null && (options.enabled ?? true),
    placeholderData: options.keep && workspaceId !== null ? keepInWorkspace(workspaceId) : undefined,
  })
}
