/**
 * One definition per read: its key and how it is asked. A page asks for it while the server draws it and the component
 * asks for the same thing in the browser, so the two cannot drift apart. No 'use client' here: the server calls these.
 */
import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'

import { aiApi } from './ai'
import { analyticsApi, type AnalyticsFilter } from './analytics'
import { automationApi } from './automation'
import { readDocument } from './client'
import { contentApi, type MediaListParams, type PostListParams } from './content-endpoints'
import { contentKeys } from './content-keys'
import { api } from './endpoints'
import { eventWebhooksApi } from './event-webhooks'
import { integrationsApi } from './integrations'
import { noticesApi, type NoticeFilter } from './notifications'
import { oauthApi, type AuthorizeParams } from './oauth'
import { plansApi } from './plans'
import { platformAppsApi, platformAppsKey, type AppScope } from './platform-apps'
import { queryKeys } from './query-keys'
import { setupApi } from './setup'
import { mcpAddress } from '../pages/mcp'

export const meQuery = () => queryOptions({ queryKey: queryKeys.me, queryFn: () => api.me.get(), staleTime: 60_000 })

export const authConfigQuery = () => queryOptions({ queryKey: queryKeys.authConfig, queryFn: () => api.auth.config(), staleTime: 5 * 60_000 })

export const workspaceQuery = (workspaceId: string) => queryOptions({ queryKey: queryKeys.workspace(workspaceId), queryFn: () => api.workspaces.get(workspaceId) })

export const permissionsQuery = () => queryOptions({ queryKey: queryKeys.permissions, queryFn: () => api.permissions(), staleTime: 10 * 60_000 })

export const brandsQuery = (workspaceId: string) => queryOptions({ queryKey: queryKeys.brands(workspaceId), queryFn: () => api.brands.list(workspaceId) })

export const brandQuery = (workspaceId: string, brandId: string) => queryOptions({ queryKey: queryKeys.brand(workspaceId, brandId), queryFn: () => api.brands.get(workspaceId, brandId) })

export const websitesQuery = (workspaceId: string, brandId: string) => queryOptions({ queryKey: queryKeys.websites(workspaceId, brandId), queryFn: () => api.websites.list(workspaceId, brandId) })

export const membersQuery = (workspaceId: string) => queryOptions({ queryKey: queryKeys.members(workspaceId), queryFn: () => api.members.list(workspaceId) })

export const invitationsQuery = (workspaceId: string) => queryOptions({ queryKey: queryKeys.invitations(workspaceId), queryFn: () => api.invitations_admin.list(workspaceId) })

export const rolesQuery = (workspaceId: string) => queryOptions({ queryKey: queryKeys.roles(workspaceId), queryFn: () => api.roles.list(workspaceId) })

export const apiKeysQuery = (workspaceId: string) => queryOptions({ queryKey: queryKeys.apiKeys(workspaceId), queryFn: () => api.apiKeys.list(workspaceId) })

export const sessionsQuery = () => queryOptions({ queryKey: queryKeys.sessions, queryFn: () => api.me.sessions() })

export const auditQuery = (workspaceId: string, action: string, limit = 50) =>
  infiniteQueryOptions({
    queryKey: [...queryKeys.audit(workspaceId, action), limit],
    queryFn: ({ pageParam }) => api.audit.list(workspaceId, { action: action || undefined, cursor: pageParam, limit }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor,
  })

export const capabilitiesQuery = (workspaceId: string) =>
  queryOptions({ queryKey: contentKeys.capabilities(workspaceId), queryFn: () => contentApi.capabilities(workspaceId), staleTime: 10 * 60_000 })

export const socialAccountsQuery = (workspaceId: string, brandId: string | undefined) =>
  queryOptions({ queryKey: contentKeys.socialAccounts(workspaceId, brandId ?? 'all'), queryFn: () => contentApi.socialAccounts.list(workspaceId, brandId) })

export const postsQuery = (workspaceId: string, params: PostListParams) =>
  infiniteQueryOptions({
    queryKey: contentKeys.posts(workspaceId, params),
    queryFn: ({ pageParam }) => contentApi.posts.list(workspaceId, { ...params, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor,
  })

export const postQuery = (workspaceId: string, postId: string) =>
  queryOptions({ queryKey: contentKeys.post(workspaceId, postId), queryFn: () => contentApi.posts.get(workspaceId, postId), staleTime: 0 })

export const pendingApprovalsQuery = (workspaceId: string) => queryOptions({ queryKey: contentKeys.approvals(workspaceId), queryFn: () => contentApi.approvals.pending(workspaceId) })

export type CalendarParams = { from: string; to: string; brand_id?: string; timezone?: string }

export const calendarQuery = (workspaceId: string, params: CalendarParams | null) =>
  queryOptions({ queryKey: contentKeys.calendar(workspaceId, params), queryFn: () => contentApi.calendar(workspaceId, params as CalendarParams) })

export const queueQuery = (workspaceId: string, brandId: string | undefined) =>
  queryOptions({ queryKey: contentKeys.queue(workspaceId, brandId ?? 'all'), queryFn: () => contentApi.queue.get(workspaceId, { brand_id: brandId }) })

export const campaignsQuery = (workspaceId: string, brandId: string | undefined) =>
  queryOptions({ queryKey: contentKeys.campaigns(workspaceId, brandId ?? 'all'), queryFn: () => contentApi.campaigns.list(workspaceId, brandId) })

export const mediaQuery = (workspaceId: string, params: MediaListParams) =>
  infiniteQueryOptions({
    queryKey: contentKeys.media(workspaceId, params),
    queryFn: ({ pageParam }) => contentApi.media.list(workspaceId, { ...params, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor,
  })

export const mediaFoldersQuery = (workspaceId: string, brandId: string) =>
  queryOptions({ queryKey: contentKeys.mediaFolders(workspaceId, brandId), queryFn: () => contentApi.media.folders(workspaceId, brandId) })

export const notificationsQuery = (workspaceId: string) => queryOptions({ queryKey: contentKeys.notifications(workspaceId), queryFn: () => contentApi.notifications.list(workspaceId) })

export const noticesPageQuery = (workspaceId: string, filter: NoticeFilter) =>
  infiniteQueryOptions({
    queryKey: [...contentKeys.notifications(workspaceId), 'page', filter],
    queryFn: ({ pageParam }) => noticesApi.page(workspaceId, filter, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
  })

export const templatesKey = (workspaceId: string, brandId?: string) => ['workspaces', workspaceId, 'templates', brandId ?? 'all'] as const

export const templatesQuery = (workspaceId: string, brandId?: string) =>
  queryOptions({ queryKey: templatesKey(workspaceId, brandId), queryFn: () => contentApi.templates.list(workspaceId, brandId) })

export const planQuery = (workspaceId: string) =>
  queryOptions({ queryKey: ['workspaces', workspaceId, 'plan'], queryFn: () => plansApi.own(workspaceId), staleTime: 5 * 60_000, retry: false })

export const billingQuery = (workspaceId: string) =>
  queryOptions({ queryKey: ['workspaces', workspaceId, 'billing'], queryFn: () => plansApi.billing(workspaceId), staleTime: 5 * 60_000, retry: false })

export const plansKey = ['operator', 'plans'] as const

export const operatorPlansQuery = () => queryOptions({ queryKey: plansKey, queryFn: () => plansApi.list(), retry: false })

export const preferencesKey = (workspaceId: string) => ['workspaces', workspaceId, 'notification-preferences'] as const

export const preferencesQuery = (workspaceId: string) => queryOptions({ queryKey: preferencesKey(workspaceId), queryFn: () => noticesApi.preferences(workspaceId) })

export const GRANTS_KEY = ['oauth-grants'] as const

export const grantsQuery = () => queryOptions({ queryKey: GRANTS_KEY, queryFn: () => oauthApi.grants() })

export const setupStatusQuery = () => queryOptions({ queryKey: ['operator', 'setup'], queryFn: () => setupApi.status() })

export const integrationsKey = (workspaceId: string) => ['workspaces', workspaceId, 'integrations'] as const

export const integrationsQuery = (workspaceId: string) => queryOptions({ queryKey: integrationsKey(workspaceId), queryFn: () => integrationsApi.list(workspaceId) })

export const eventWebhooksKey = (workspaceId: string) => ['workspaces', workspaceId, 'event-webhooks'] as const

export const eventWebhooksQuery = (workspaceId: string) => queryOptions({ queryKey: eventWebhooksKey(workspaceId), queryFn: () => eventWebhooksApi.list(workspaceId) })

export const articlesQuery = (workspaceId: string, params: { brand_id?: string; status: string }) =>
  infiniteQueryOptions({
    queryKey: ['workspaces', workspaceId, 'articles', params],
    queryFn: ({ pageParam }) => integrationsApi.articles(workspaceId, { ...params, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.nextCursor,
  })

export const platformAppsQuery = (workspaceId: string, scope: AppScope) =>
  queryOptions({ queryKey: platformAppsKey(workspaceId, scope), queryFn: () => platformAppsApi.list(workspaceId, scope) })

export const aiProvidersQuery = (workspaceId: string) => queryOptions({ queryKey: ['workspaces', workspaceId, 'ai', 'providers'], queryFn: () => aiApi.providers(workspaceId) })

export const aiUsageQuery = (workspaceId: string, month: string, brandId: string | undefined) =>
  queryOptions({ queryKey: ['workspaces', workspaceId, 'ai', 'usage', month, brandId], queryFn: () => aiApi.usage(workspaceId, { month: month || undefined, brand_id: brandId }) })

export const automationsQuery = (workspaceId: string) => queryOptions({ queryKey: ['workspaces', workspaceId, 'automations'], queryFn: () => automationApi.list(workspaceId) })

export const automationWebhooksQuery = (workspaceId: string) =>
  queryOptions({ queryKey: ['workspaces', workspaceId, 'automation-webhooks'], queryFn: () => automationApi.webhooks(workspaceId) })

const reportKey = (workspaceId: string, name: string, params: unknown) => ['workspaces', workspaceId, 'analytics', name, params] as const

export const analyticsOverviewQuery = (workspaceId: string, filter: AnalyticsFilter) =>
  queryOptions({ queryKey: reportKey(workspaceId, 'overview', filter), queryFn: () => analyticsApi.overview(workspaceId, filter) })

export const analyticsUsageQuery = (workspaceId: string, filter: AnalyticsFilter) =>
  queryOptions({ queryKey: reportKey(workspaceId, 'usage', filter), queryFn: () => analyticsApi.usage(workspaceId, filter) })

/** What one version sends to each account: its texts per platform, hashtags and link put together by the server. */
export const postPreviewQuery = (workspaceId: string, postId: string, versionId: string) =>
  queryOptions({ queryKey: contentKeys.postPreview(workspaceId, postId, versionId), queryFn: () => contentApi.posts.preview(workspaceId, postId, versionId) })

export const postApprovalsQuery = (workspaceId: string, postId: string) =>
  queryOptions({ queryKey: contentKeys.postApprovals(workspaceId, postId), queryFn: () => contentApi.approvals.forPost(workspaceId, postId) })

/** The choices a TikTok account offers at the moment; its owner can change them in the TikTok app. */
export const tiktokCreatorQuery = (workspaceId: string, accountId: string) =>
  queryOptions({
    queryKey: [...contentKeys.socialAccountsRoot(workspaceId), accountId, 'tiktok-creator'],
    queryFn: () => contentApi.socialAccounts.tiktokCreator(workspaceId, accountId),
    staleTime: 60_000,
  })

export const aiStatusQuery = (workspaceId: string) => queryOptions({ queryKey: ['workspaces', workspaceId, 'ai', 'status'], queryFn: () => aiApi.status(workspaceId) })

export const operatorWorkspacesQuery = (search: string) => queryOptions({ queryKey: ['operator', 'workspaces', search], queryFn: () => plansApi.workspaces(search) })

export const consentQuery = (params: AuthorizeParams) => queryOptions({ queryKey: ['oauth-consent', params], queryFn: () => oauthApi.consent(params), retry: false })

/** Where an assistant connects: a fact of the installation, which does not change while the page is open. */
export const mcpAddressQuery = () =>
  queryOptions({ queryKey: ['mcp-address'], queryFn: async () => mcpAddress(await readDocument('/.well-known/oauth-protected-resource/mcp')), retry: false, staleTime: Infinity })
