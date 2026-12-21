'use client'

import { useInfiniteQuery, useQuery } from '@tanstack/react-query'

import { api } from './endpoints'
import { queryKeys } from './query-keys'

export function useMe(options: { skipAuthRedirect?: boolean } = {}) {
  return useQuery({
    queryKey: queryKeys.me,
    queryFn: api.me.get,
    staleTime: 60_000,
    meta: { skipAuthRedirect: options.skipAuthRedirect ?? true },
  })
}

export function useAuthConfig() {
  return useQuery({ queryKey: queryKeys.authConfig, queryFn: api.auth.config, staleTime: 5 * 60_000, meta: { skipAuthRedirect: true } })
}

export function useWorkspaceDetail(workspaceId: string | null) {
  return useQuery({
    queryKey: queryKeys.workspace(workspaceId ?? 'none'),
    queryFn: () => api.workspaces.get(workspaceId as string),
    enabled: workspaceId !== null,
  })
}

export function usePermissionCatalog() {
  return useQuery({ queryKey: queryKeys.permissions, queryFn: api.permissions, staleTime: 10 * 60_000 })
}

export function useBrands(workspaceId: string | null, enabled = true) {
  return useQuery({
    queryKey: queryKeys.brands(workspaceId ?? 'none'),
    queryFn: () => api.brands.list(workspaceId as string),
    enabled: workspaceId !== null && enabled,
  })
}

export function useBrand(workspaceId: string | null, brandId: string) {
  return useQuery({
    queryKey: queryKeys.brand(workspaceId ?? 'none', brandId),
    queryFn: () => api.brands.get(workspaceId as string, brandId),
    enabled: workspaceId !== null,
  })
}

export function useWebsites(workspaceId: string | null, brandId: string | null) {
  return useQuery({
    queryKey: queryKeys.websites(workspaceId ?? 'none', brandId ?? 'none'),
    queryFn: () => api.websites.list(workspaceId as string, brandId as string),
    enabled: workspaceId !== null && brandId !== null,
  })
}

export function useMembers(workspaceId: string | null, enabled = true) {
  return useQuery({
    queryKey: queryKeys.members(workspaceId ?? 'none'),
    queryFn: () => api.members.list(workspaceId as string),
    enabled: workspaceId !== null && enabled,
  })
}

export function useInvitations(workspaceId: string | null, enabled = true) {
  return useQuery({
    queryKey: queryKeys.invitations(workspaceId ?? 'none'),
    queryFn: () => api.invitations_admin.list(workspaceId as string),
    enabled: workspaceId !== null && enabled,
  })
}

export function useRoles(workspaceId: string | null, enabled = true) {
  return useQuery({
    queryKey: queryKeys.roles(workspaceId ?? 'none'),
    queryFn: () => api.roles.list(workspaceId as string),
    enabled: workspaceId !== null && enabled,
  })
}

export function useApiKeys(workspaceId: string | null, enabled = true) {
  return useQuery({
    queryKey: queryKeys.apiKeys(workspaceId ?? 'none'),
    queryFn: () => api.apiKeys.list(workspaceId as string),
    enabled: workspaceId !== null && enabled,
  })
}

export function useSessions() {
  return useQuery({ queryKey: queryKeys.sessions, queryFn: api.me.sessions })
}

export function useAuditLogs(workspaceId: string | null, action: string, options: { enabled?: boolean; limit?: number } = {}) {
  return useInfiniteQuery({
    queryKey: [...queryKeys.audit(workspaceId ?? 'none', action), options.limit ?? 50],
    queryFn: ({ pageParam }) =>
      api.audit.list(workspaceId as string, { action: action || undefined, cursor: pageParam, limit: options.limit ?? 50 }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor,
    enabled: workspaceId !== null && (options.enabled ?? true),
  })
}
