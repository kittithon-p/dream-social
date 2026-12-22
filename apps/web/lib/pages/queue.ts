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
