import type { MediaUsage } from '@/lib/api/content-schemas'

// Posts in the other states have either published the file or keep the server from deleting it.
const UNPUBLISHED = ['DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'FAILED', 'CANCELLED', 'EXPIRED']

/** Titles of the posts that would lose the file when it is deleted, one per post. */
export function unpublishedUses(rows: readonly MediaUsage[], untitled: string): string[] {
  const posts = new Map<string, string>()
  for (const row of rows) if (UNPUBLISHED.includes(row.status)) posts.set(row.post_id, row.title || untitled)
  return [...posts.values()]
}
