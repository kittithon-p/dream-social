/**
 * What the server knows about the person whose page it is drawing. Everything here is made anew for each request (React
 * `cache`) and is read with that person's session: nothing is kept between two requests.
 */
import 'server-only'

import { dehydrate, hashKey, QueryClient, type DehydratedState, type FetchInfiniteQueryOptions, type FetchQueryOptions, type QueryKey } from '@tanstack/react-query'
import { cookies, headers } from 'next/headers'
import { cache } from 'react'

import '@/lib/api/server'
import { isApiError } from '@/lib/api/client'
import { billingQuery, brandsQuery, meQuery, notificationsQuery, planQuery, workspaceQuery } from '@/lib/api/queries'
import type { Brand, Me, WorkspaceAccess, WorkspaceDetail } from '@/lib/api/schemas'
import { parseChoices, resolveBrandSelection, resolveWorkspaceId, ALL_BRANDS, type Choices } from '@/lib/choices'
import { safeTimeZone } from '@/lib/datetime'
import { hasPermission } from '@/lib/permissions'

const SESSION_COOKIE = 'ds_session'

export const requestClient = cache(() => new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } }))

export const requestChoices = cache(async (): Promise<Choices> => {
  const jar = await cookies()
  return parseChoices((name) => jar.get(name)?.value)
})

/**
 * Whether a browser is loading this as a page. The router's own fetches, also the ones for links it may follow, are not:
 * for them the app's layout outside the frame must ask the API nothing.
 */
export const isDocumentRequest = cache(async () => (await headers()).get('accept')?.includes('text/html') === true)

/** Who is asking. `error` is the refusal of the API when there is a session cookie that it does not accept. */
export const signedIn = cache(async (): Promise<{ me?: Me; error?: { status: number; code: string } }> => {
  if (!(await cookies()).has(SESSION_COOKIE)) return {}
  try {
    return { me: await requestClient().fetchQuery(meQuery()) }
  } catch (error) {
    return isApiError(error) ? { error: { status: error.status, code: error.code } } : {}
  }
})

export interface Scope {
  client: QueryClient
  me: Me
  workspaceId: string
  detail: WorkspaceDetail
  access: WorkspaceAccess
  can: (permission: string) => boolean
  /** Every brand of the workspace this person may see; empty without brands.read. */
  brands: Brand[]
  /** The chosen brand; undefined while all brands are shown. */
  brandId: string | undefined
  /** Whether the workspace has a brand that a post can be written for. */
  hasActiveBrand: boolean
  timeZone: string
  now: Date
}

/** Which workspace is asked about, and what the person may see there. Null when a page cannot be drawn for it here. */
const requestWorkspace = cache(async () => {
  const { me } = await signedIn()
  if (!me) return null
  const choices = await requestChoices()
  const workspaceId = resolveWorkspaceId(choices.workspaceId, me.workspaces)
  if (!workspaceId) return null
  const detail = await requestClient()
    .fetchQuery(workspaceQuery(workspaceId))
    .catch(() => undefined)
  if (!detail) return null
  return { me, choices, workspaceId, detail, can: (permission: string) => hasPermission(detail.access, permission) }
})

/** What a page needs to know before it asks for its own: null when it cannot be drawn here, and then the browser asks. */
export const requestScope = cache(async (): Promise<Scope | null> => {
  const here = await requestWorkspace()
  if (!here) return null
  const { me, choices, workspaceId, detail, can } = here
  const client = requestClient()
  if (can('brands.read')) await client.prefetchQuery(brandsQuery(workspaceId))
  const brands = can('brands.read') ? (client.getQueryData(brandsQuery(workspaceId).queryKey) ?? []) : []
  const active = brands.filter((brand) => brand.status === 'active')
  const selection = resolveBrandSelection(choices.brandId, active)
  return {
    client,
    me,
    workspaceId,
    detail,
    access: detail.access,
    can,
    brands,
    brandId: selection === ALL_BRANDS ? undefined : selection,
    hasActiveBrand: active.length > 0,
    timeZone: safeTimeZone(me.user.timezone),
    now: new Date(),
  }
})

/**
 * What the menu, the top bar and the banners show besides. Only the app's layout asks: it stays while pages change, and
 * the browser keeps these up to date itself.
 */
export async function loadFrame(): Promise<void> {
  const here = await requestWorkspace()
  if (!here) return
  const { workspaceId, detail, can } = here
  const client = requestClient()
  const billing = async () => {
    const plan = await client.fetchQuery(planQuery(workspaceId))
    if (plan.enabled && detail.billing_enabled && can('billing.manage')) await client.fetchQuery(billingQuery(workspaceId))
  }
  await Promise.allSettled([client.fetchQuery(notificationsQuery(workspaceId)), detail.plans_enabled ? billing() : null])
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- the two option shapes of TanStack Query, whatever their data
export type PrefetchQuery = FetchQueryOptions<any, Error, any, any> | FetchInfiniteQueryOptions<any, Error, any, any, any>

/** What of the request's answers goes to the browser: only the keys named here. What failed is left for it to ask. */
export function handOver(client: QueryClient, keys: readonly QueryKey[]): DehydratedState {
  const wanted = new Set(keys.map((key) => hashKey(key)))
  return dehydrate(client, { shouldDehydrateQuery: (query) => wanted.has(query.queryHash) && query.state.status === 'success' })
}

/** Asks side by side. */
export async function prefetch(client: QueryClient, queries: readonly PrefetchQuery[]): Promise<DehydratedState> {
  await Promise.all(queries.map((query) => ('getNextPageParam' in query ? client.prefetchInfiniteQuery(query) : client.prefetchQuery(query))))
  return handOver(client, queries.map((query) => query.queryKey))
}
