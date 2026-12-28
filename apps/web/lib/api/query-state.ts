import type { QueryClient, QueryKey, Updater } from '@tanstack/react-query'

import { isApiError } from './client'

/** The server no longer lets this person read it, or it is gone: what was loaded before must not stay on the page. */
const REFUSED = [401, 403, 404]
const refused = (error: unknown) => isApiError(error) && REFUSED.includes(error.status)

/**
 * There is nothing to show: the first request failed, or the server refuses. After any other failed refresh the last
 * answer stays on the page, and so does whatever is being typed there; `StaleNotice` says that it may be out of date.
 */
export function unreadable<Q extends { isError: boolean; data: unknown; error: unknown }>(query: Q): query is Extract<Q, { isError: true }> {
  return query.isError && (query.data === undefined || refused(query.error))
}

/** The page still shows an older answer because the refresh failed. */
export function isStale(state: { status: string; data: unknown; error: unknown }): boolean {
  return state.status === 'error' && state.data !== undefined && !refused(state.error)
}

/**
 * Shows the answer of a save. A refresh of the same data may have been read before the save and arrive after it: it is
 * stopped first, or the page would go back to the old values although it said that they were saved.
 */
export async function takeOver<T>(queryClient: QueryClient, queryKey: QueryKey, value: Updater<T | undefined, T | undefined>): Promise<void> {
  await queryClient.cancelQueries({ queryKey, exact: true })
  queryClient.setQueryData<T>(queryKey, value)
}
