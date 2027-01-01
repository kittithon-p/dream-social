import { HydrationBoundary } from '@tanstack/react-query'

import { prefetch, requestScope, type PrefetchQuery, type Scope } from '@/lib/server/scope'

/**
 * Asks on the server for what a page asks for while it opens, so that it is drawn complete. `queries` names only what
 * this person may read; the page keeps asking on its own, and shows what went wrong as it always has.
 */
export async function Prefetched({ queries, children }: { queries: (scope: Scope) => PrefetchQuery[] | Promise<PrefetchQuery[]>; children: React.ReactNode }) {
  const scope = await requestScope()
  const state = scope ? await prefetch(scope.client, await queries(scope)) : undefined
  return <HydrationBoundary state={state}>{children}</HydrationBoundary>
}
