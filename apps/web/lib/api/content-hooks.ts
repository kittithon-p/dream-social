'use client'

import { queryOptions, useInfiniteQuery, useQuery } from '@tanstack/react-query'

import { contentApi, type MediaListParams, type PostListParams } from './content-endpoints'
import { contentKeys } from './content-keys'
import type { PostPreview } from './content-schemas'
import {
  calendarQuery,
  campaignsQuery,
  capabilitiesQuery,
  mediaFoldersQuery,
  mediaQuery,
  notificationsQuery,
  pendingApprovalsQuery,
  postQuery,
  postsQuery,
  queueQuery,
  socialAccountsQuery,
  type CalendarParams,
} from './queries'

/**
 * While another filter of a list is asked for, the list goes on showing what it showed. Only the
 * caller knows whether that is harmless: a view is, a picker in a form is not, because what it shows
 * could be chosen. An answer of another workspace is never kept.
 */
export function keepInWorkspace(workspaceId: string) {
  return <T>(previous: T | undefined, query?: { queryKey: readonly unknown[] }): T | undefined => (query?.queryKey[1] === workspaceId ? previous : undefined)
}

export type ListOptions = { keep?: boolean }

export function useCapabilities(workspaceId: string, enabled = true) {
  return useQuery({ ...capabilitiesQuery(workspaceId), enabled })
}

export function useSocialAccounts(workspaceId: string, brandId: string | undefined, enabled = true, { keep = false }: ListOptions = {}) {
  return useQuery({ ...socialAccountsQuery(workspaceId, brandId), enabled, placeholderData: keep ? keepInWorkspace(workspaceId) : undefined })
}

export function usePosts(workspaceId: string, params: PostListParams, enabled = true, { keep = false }: ListOptions = {}) {
  return useInfiniteQuery({ ...postsQuery(workspaceId, params), enabled, placeholderData: keep ? keepInWorkspace(workspaceId) : undefined })
}

const IN_FLIGHT = new Set(['QUEUED', 'PROCESSING'])

export function usePost(workspaceId: string, postId: string | null) {
  return useQuery({
    ...postQuery(workspaceId, postId ?? 'none'),
    enabled: postId !== null,
    // While a post is on its way out, look again: nobody should have to reload to learn how it went.
    refetchInterval: (query) => (query.state.data && IN_FLIGHT.has(query.state.data.post.status) ? 4000 : false),
  })
}

/** What one version sends to each account: its texts per platform, hashtags and link put together by the server. */
export function postPreviewQuery(workspaceId: string, postId: string, versionId: string) {
  return queryOptions({
    queryKey: contentKeys.postPreview(workspaceId, postId, versionId),
    queryFn: () => contentApi.posts.preview(workspaceId, postId, versionId),
  })
}

/** The choices a TikTok account offers at the moment; its owner can change them in the TikTok app. */
export function tiktokCreatorQuery(workspaceId: string, accountId: string) {
  return queryOptions({
    queryKey: [...contentKeys.socialAccountsRoot(workspaceId), accountId, 'tiktok-creator'],
    queryFn: () => contentApi.socialAccounts.tiktokCreator(workspaceId, accountId),
    staleTime: 60_000,
  })
}

/** Asks again while something stands in the way of a version: a file may be ready, or an account back, a moment later. */
export const whileBlocked = (query: { state: { data: PostPreview | undefined } }) => (query.state.data?.blocking ? 10_000 : false)

export function usePostApprovals(workspaceId: string, postId: string | null) {
  return useQuery({
    queryKey: contentKeys.postApprovals(workspaceId, postId ?? 'none'),
    queryFn: () => contentApi.approvals.forPost(workspaceId, postId as string),
    enabled: postId !== null,
  })
}

export function usePendingApprovals(workspaceId: string, enabled = true) {
  return useQuery({ ...pendingApprovalsQuery(workspaceId), enabled })
}

export function useCalendar(workspaceId: string, params: CalendarParams | null) {
  return useQuery({ ...calendarQuery(workspaceId, params), enabled: params !== null, placeholderData: keepInWorkspace(workspaceId) })
}

export function useQueue(workspaceId: string, brandId: string | undefined, enabled = true, { keep = false }: ListOptions = {}) {
  return useQuery({ ...queueQuery(workspaceId, brandId), enabled, refetchInterval: 60_000, placeholderData: keep ? keepInWorkspace(workspaceId) : undefined })
}

export function useCampaigns(workspaceId: string, brandId: string | undefined, enabled = true, { keep = false }: ListOptions = {}) {
  return useQuery({ ...campaignsQuery(workspaceId, brandId), enabled, placeholderData: keep ? keepInWorkspace(workspaceId) : undefined })
}

export function useMedia(workspaceId: string, params: MediaListParams, enabled = true, { keep = false }: ListOptions = {}) {
  return useInfiniteQuery({
    ...mediaQuery(workspaceId, params),
    enabled,
    placeholderData: keep ? keepInWorkspace(workspaceId) : undefined,
    // Poll while the worker is still processing anything on screen.
    refetchInterval: (query) =>
      query.state.data?.pages.some((page) => page.data.some((asset) => asset.status === 'processing')) ? 5_000 : false,
  })
}

export function useMediaFolders(workspaceId: string, brandId: string | null) {
  return useQuery({ ...mediaFoldersQuery(workspaceId, brandId ?? 'none'), enabled: brandId !== null })
}

export function useMediaUsage(workspaceId: string, mediaId: string | null) {
  return useQuery({
    queryKey: contentKeys.mediaUsage(workspaceId, mediaId ?? 'none'),
    queryFn: () => contentApi.media.usage(workspaceId, mediaId as string),
    enabled: mediaId !== null,
  })
}

export function useNotifications(workspaceId: string) {
  return useQuery({
    ...notificationsQuery(workspaceId),
    refetchInterval: 60_000,
    meta: { skipAuthRedirect: false },
  })
}
