import type { CalendarItem, PostStatus } from '@/lib/api/content-schemas'

export type PostListVariant = 'drafts' | 'published' | 'failed'

/** Statuses each list page requests from GET /posts. */
export const LIST_STATUSES: Record<PostListVariant, readonly PostStatus[]> = {
  // Approved but not yet scheduled posts have no other list: without it an approval leads nowhere.
  // Cancelled and expired posts can be scheduled or sent again, so they have to be findable.
  drafts: ['DRAFT', 'REJECTED', 'PENDING_REVIEW', 'APPROVED', 'CANCELLED', 'EXPIRED'],
  published: ['PUBLISHED', 'PARTIALLY_PUBLISHED'],
  failed: ['FAILED', 'UNKNOWN'],
}

/** Posts that can have a destination to send again (or, when unconfirmed, to check): see retry-failed in the API. */
export const RETRYABLE_POST_STATUSES: ReadonlySet<string> = new Set(['FAILED', 'UNKNOWN', 'PARTIALLY_PUBLISHED'])

export interface PublishedLink {
  provider: string
  account: string
  url: string
}

/** Public post links per post id. Only http(s) URLs are kept (they come from third-party APIs). */
export function publishedLinks(items: readonly CalendarItem[]): Map<string, PublishedLink[]> {
  const links = new Map<string, PublishedLink[]>()
  for (const item of items) {
    if (!item.external_url || !/^https?:\/\//i.test(item.external_url)) continue
    const list = links.get(item.post_id) ?? []
    list.push({ provider: item.provider, account: item.account_name, url: item.external_url })
    links.set(item.post_id, list)
  }
  return links
}

/** The range the published list reads its public links from: whole days, so that server and browser ask for the same. */
export function publishedRange(now: Date): { from: string; to: string } {
  const day = 86_400_000
  const today = Math.floor(now.getTime() / day) * day
  return { from: new Date(today - 99 * day).toISOString(), to: new Date(today + 2 * day).toISOString() }
}
