import type { QueueItem } from '@/lib/api/content-schemas'

export interface AccountGroup {
  accountId: string
  items: QueueItem[]
}

/** Groups queue items per account, earliest first; items without a time go last. */
export function groupByAccount(items: readonly QueueItem[]): AccountGroup[] {
  const time = (item: QueueItem) => (item.scheduled_at ? Date.parse(item.scheduled_at) : Number.POSITIVE_INFINITY)
  const sorted = [...items].sort((a, b) => time(a) - time(b) || 0)
  const groups = new Map<string, QueueItem[]>()
  for (const item of sorted) {
    const list = groups.get(item.social_account_id)
    if (list) list.push(item)
    else groups.set(item.social_account_id, [item])
  }
  return Array.from(groups, ([accountId, grouped]) => ({ accountId, items: grouped }))
}

export type Overdue = 'spread' | 'publish_now' | 'draft'

/** What one choice moves: destinations, except for drafts, where whole posts go back. */
export function resumeTouches(choice: Overdue, counts: { late: number; waiting: number; draft_posts: number }): { moved: number; stay: number } {
  // What already waits for a decision is left waiting by new times; only "now" and "drafts" take it.
  if (choice === 'spread') return { moved: counts.late, stay: counts.waiting }
  if (choice === 'publish_now') return { moved: counts.late + counts.waiting, stay: 0 }
  return { moved: counts.draft_posts, stay: 0 }
}
