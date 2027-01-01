/**
 * What each page asks for while it opens, with the parameters it opens with: filters as they are before anyone
 * touches them, the tab its address names. Each list holds only what the person may read, as the page does.
 */
import 'server-only'

import { hashtagSetsQuery } from '@/lib/api/hashtag-sets'
import { postingScheduleQuery } from '@/lib/api/posting-schedule'
import {
  aiProvidersQuery,
  aiStatusQuery,
  aiUsageQuery,
  analyticsOverviewQuery,
  analyticsUsageQuery,
  apiKeysQuery,
  articlesQuery,
  auditQuery,
  automationsQuery,
  automationWebhooksQuery,
  brandQuery,
  calendarQuery,
  campaignsQuery,
  capabilitiesQuery,
  grantsQuery,
  integrationsQuery,
  invitationsQuery,
  mcpAddressQuery,
  mediaFoldersQuery,
  mediaQuery,
  membersQuery,
  noticesPageQuery,
  operatorPlansQuery,
  operatorWorkspacesQuery,
  pendingApprovalsQuery,
  platformAppsQuery,
  postApprovalsQuery,
  postPreviewQuery,
  postQuery,
  postsQuery,
  preferencesQuery,
  queueQuery,
  rolesQuery,
  sessionsQuery,
  setupStatusQuery,
  socialAccountsQuery,
  websitesQuery,
} from '@/lib/api/queries'
import { postSeriesQuery } from '@/lib/api/series'
import { firstDayOfWeek } from '@/lib/i18n'
import { lastDays } from '@/lib/pages/analytics'
import { sanitizePrefix } from '@/lib/pages/audit'
import { calendarFirstRange } from '@/lib/pages/calendar-range'
import { monthRange } from '@/lib/pages/dashboard'
import { LIST_STATUSES, publishedRange, type PostListVariant } from '@/lib/pages/post-list'
import { requestLocale } from '@/lib/server-locale'
import type { PrefetchQuery, Scope } from '@/lib/server/scope'

/** The search parameters of the request, as Next gives them to a page. */
export type Search = Record<string, string | string[] | undefined>

/** The first value, as URLSearchParams.get gives it to the page in the browser. */
export const param = (search: Search, name: string): string | undefined => [search[name]].flat()[0]

const when = (allowed: boolean, ...queries: PrefetchQuery[]): PrefetchQuery[] => (allowed ? queries : [])

/** The "getting started" steps, shown above several pages while the workspace is being set up. */
function gettingStarted({ can, workspaceId, hasActiveBrand }: Scope): PrefetchQuery[] {
  if (!(can('brands.read') && can('social_accounts.read') && can('posts.read'))) return []
  return [
    capabilitiesQuery(workspaceId),
    ...when(
      hasActiveBrand,
      socialAccountsQuery(workspaceId, undefined),
      postsQuery(workspaceId, { limit: 1 }),
      postsQuery(workspaceId, { status: 'PUBLISHED,PARTIALLY_PUBLISHED', limit: 1 }),
      postsQuery(workspaceId, { status: 'APPROVED,PENDING_REVIEW,DRAFT', limit: 10 }),
    ),
  ]
}

export function dashboardQueries(scope: Scope): PrefetchQuery[] {
  const { can, workspaceId, brandId, timeZone, now } = scope
  const days = { ...lastDays(now, timeZone), brand_id: brandId }
  return [
    ...when(can('members.read'), membersQuery(workspaceId)),
    ...when(can('audit.read'), auditQuery(workspaceId, '', 8)),
    ...when(
      can('posts.read'),
      calendarQuery(workspaceId, { ...monthRange(now, timeZone), brand_id: brandId, timezone: timeZone }),
      pendingApprovalsQuery(workspaceId),
      queueQuery(workspaceId, brandId),
      postsQuery(workspaceId, { brand_id: brandId, status: 'FAILED,UNKNOWN' }),
    ),
    ...when(can('social_accounts.read'), socialAccountsQuery(workspaceId, brandId)),
    ...when(can('analytics.read'), analyticsOverviewQuery(workspaceId, days), analyticsUsageQuery(workspaceId, days)),
    ...gettingStarted(scope),
  ]
}

export function postListQueries({ can, workspaceId, brandId, now }: Scope, variant: PostListVariant): PrefetchQuery[] {
  return when(
    can('posts.read'),
    postsQuery(workspaceId, { brand_id: brandId, status: LIST_STATUSES[variant].join(','), q: undefined }),
    ...when(variant === 'published', calendarQuery(workspaceId, { ...publishedRange(now), brand_id: brandId })),
  )
}

export async function composerQueries(scope: Scope, search: Search): Promise<PrefetchQuery[]> {
  const { client, can, workspaceId, brandId, hasActiveBrand, brands } = scope
  const editing = param(search, 'post')
  if (!can('posts.read')) return []
  if (!editing && !hasActiveBrand) return gettingStarted(scope)
  // A saved post keeps its brand; a new one takes the chosen brand, or the only one there is.
  let postBrand: string | undefined
  const queries: PrefetchQuery[] = []
  if (editing) {
    const post = postQuery(workspaceId, editing)
    postBrand = (await client.fetchQuery(post).catch(() => undefined))?.post.brand_id
    if (!postBrand) return [post]
    queries.push(post)
  } else {
    const active = brands.filter((brand) => brand.status === 'active')
    postBrand = brandId ?? (active.length === 1 ? active[0]?.id : undefined)
    queries.push(...gettingStarted(scope))
  }
  queries.push(...when(can('social_accounts.read'), capabilitiesQuery(workspaceId)), ...when(can('ai.use'), aiStatusQuery(workspaceId)))
  if (postBrand) {
    queries.push(campaignsQuery(workspaceId, postBrand), ...when(can('social_accounts.read'), socialAccountsQuery(workspaceId, postBrand)), ...when(can('brands.read'), hashtagSetsQuery(workspaceId, postBrand)))
  }
  return queries
}

export async function postPageQueries({ client, can, workspaceId }: Scope, postId: string): Promise<PrefetchQuery[]> {
  if (!can('posts.read')) return []
  const post = postQuery(workspaceId, postId)
  const detail = await client.fetchQuery(post).catch(() => undefined)
  if (!detail) return [post]
  return [post, postPreviewQuery(workspaceId, detail.post.id, detail.version.id), postApprovalsQuery(workspaceId, postId), postSeriesQuery(workspaceId, postId)]
}

export async function calendarQueries(scope: Scope): Promise<PrefetchQuery[]> {
  const { can, workspaceId, brandId, timeZone, now } = scope
  // The server cannot know how wide the screen is: both first views are asked for, the month of a wide screen and the
  // week list of a narrow one.
  const firstDay = firstDayOfWeek(await requestLocale())
  const posts = (['dayGridMonth', 'listWeek'] as const).map((view) =>
    calendarQuery(workspaceId, { ...calendarFirstRange(now, timeZone, firstDay, view), brand_id: brandId, timezone: timeZone }),
  )
  return [
    ...when(can('posts.read'), ...posts, campaignsQuery(workspaceId, brandId)),
    ...gettingStarted(scope),
  ]
}

export function queueQueries({ can, workspaceId, brandId }: Scope): PrefetchQuery[] {
  return when(can('posts.read'), queueQuery(workspaceId, brandId), ...when(can('social_accounts.read'), socialAccountsQuery(workspaceId, undefined)))
}

export function approvalsQueries({ can, workspaceId }: Scope): PrefetchQuery[] {
  return when(can('posts.read'), pendingApprovalsQuery(workspaceId))
}

export function campaignsQueries({ can, workspaceId, brandId }: Scope): PrefetchQuery[] {
  return when(can('posts.read'), campaignsQuery(workspaceId, brandId))
}

export function mediaQueries({ can, workspaceId, brandId }: Scope): PrefetchQuery[] {
  if (!can('media.read') || !brandId) return []
  return [mediaFoldersQuery(workspaceId, brandId), mediaQuery(workspaceId, { brand_id: brandId, folder_id: undefined, kind: '', q: undefined, tag: undefined })]
}

export function automationQueries({ can, workspaceId }: Scope, search: Search): PrefetchQuery[] {
  return when(can('automation.read'), param(search, 'tab') === 'webhooks' ? automationWebhooksQuery(workspaceId) : automationsQuery(workspaceId))
}

export function analyticsQueries({ can, workspaceId, brandId, timeZone, now }: Scope): PrefetchQuery[] {
  const filter = { ...lastDays(now, timeZone), brand_id: brandId, provider: undefined, simulated: undefined }
  return when(can('analytics.read'), capabilitiesQuery(workspaceId), analyticsOverviewQuery(workspaceId, filter))
}

export function aiQueries({ can, workspaceId, brandId, timeZone, now }: Scope): PrefetchQuery[] {
  if (can('settings.manage')) return [aiProvidersQuery(workspaceId)]
  return when(can('analytics.read'), aiUsageQuery(workspaceId, lastDays(now, timeZone).to.slice(0, 7), brandId))
}

export function activityQueries({ can, workspaceId }: Scope, search: Search): PrefetchQuery[] {
  return when(can('audit.read'), auditQuery(workspaceId, sanitizePrefix(param(search, 'action') ?? '')))
}

export function notificationsPageQueries({ workspaceId, brandId }: Scope): PrefetchQuery[] {
  return [noticesPageQuery(workspaceId, { unread: false, kind: '', brand_id: brandId })]
}

export function socialAccountsQueries(scope: Scope): PrefetchQuery[] {
  const { can, workspaceId, brandId } = scope
  return when(
    can('social_accounts.read'),
    socialAccountsQuery(workspaceId, brandId),
    capabilitiesQuery(workspaceId),
    ...when(can('social_accounts.manage'), platformAppsQuery(workspaceId, 'workspace')),
    ...gettingStarted(scope),
  )
}

export function brandQueries({ can, workspaceId }: Scope, id: string): PrefetchQuery[] {
  if (!can('brands.read')) return []
  return [
    brandQuery(workspaceId, id),
    websitesQuery(workspaceId, id),
    hashtagSetsQuery(workspaceId, id),
    postingScheduleQuery(workspaceId, id),
    ...when(can('social_accounts.read'), socialAccountsQuery(workspaceId, id)),
  ]
}

export function teamQueries({ can, workspaceId }: Scope, search: Search): PrefetchQuery[] {
  if (!can('members.read')) return []
  const tab = param(search, 'tab')
  if (tab === 'roles') return [rolesQuery(workspaceId)]
  if (tab === 'invitations' && can('members.manage')) return [invitationsQuery(workspaceId), rolesQuery(workspaceId)]
  return [membersQuery(workspaceId), ...when(can('members.manage'), rolesQuery(workspaceId))]
}

export function apiKeysQueries({ can, workspaceId }: Scope): PrefetchQuery[] {
  return [mcpAddressQuery(), ...when(can('api_keys.manage'), apiKeysQuery(workspaceId))]
}

export function integrationsQueries({ can, workspaceId, brandId }: Scope): PrefetchQuery[] {
  if (can('integrations.manage')) return [integrationsQuery(workspaceId)]
  return when(can('posts.read'), articlesQuery(workspaceId, { brand_id: brandId, status: '' }))
}

export function settingsQueries({ me, detail, workspaceId }: Scope, search: Search): PrefetchQuery[] {
  const tab = param(search, 'tab')
  const operator = me.user.is_super_admin && detail.plans_enabled
  // The list of tabs depends on whether this person runs the plans.
  const tabs = when(operator, operatorPlansQuery())
  if (tab === 'security') return [...tabs, sessionsQuery(), grantsQuery()]
  if (tab === 'notifications') return [...tabs, preferencesQuery(workspaceId)]
  if (tab === 'setup' && me.user.is_super_admin) return [...tabs, setupStatusQuery()]
  if (tab === 'operator' && operator) return [...tabs, operatorWorkspacesQuery('')]
  return tabs
}
