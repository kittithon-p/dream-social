import { describe, expect, it } from 'vitest'

import type { CalendarItem, MediaFolder, QueueItem } from '@/lib/api/content-schemas'
import { flattenFolders } from '@/lib/pages/folders'
import { LIST_STATUSES, publishedLinks } from '@/lib/pages/post-list'
import { groupByAccount } from '@/lib/pages/queue'

const queueItem = (id: string, account: string, at: string | null) => ({ target_id: id, social_account_id: account, scheduled_at: at }) as QueueItem

describe('groupByAccount', () => {
  it('orders items by time within each account and puts untimed ones last', () => {
    const groups = groupByAccount([
      queueItem('late', 'a', '2026-12-23T00:00:00Z'),
      queueItem('none', 'a', null),
      queueItem('early', 'a', '2026-12-22T00:00:00Z'),
      queueItem('other', 'b', '2026-12-21T00:00:00Z'),
    ])
    expect(groups.map((group) => [group.accountId, group.items.map((item) => item.target_id)])).toEqual([
      ['b', ['other']],
      ['a', ['early', 'late', 'none']],
    ])
  })
})

describe('publishedLinks', () => {
  const item = (post: string, url: string | null) => ({ post_id: post, provider: 'mock', account_name: 'Mock', external_url: url }) as CalendarItem

  it('keeps only http(s) links, grouped by post', () => {
    const links = publishedLinks([item('p1', 'https://example.test/1'), item('p1', 'javascript:alert(1)'), item('p2', null)])
    expect(links.get('p1')?.map((link) => link.url)).toEqual(['https://example.test/1'])
    expect(links.has('p2')).toBe(false)
  })

  it('keeps unknown results on the failed page, not the published page', () => {
    expect(LIST_STATUSES.failed).toEqual(['FAILED', 'UNKNOWN'])
    expect(LIST_STATUSES.published).not.toContain('UNKNOWN')
  })
})

describe('flattenFolders', () => {
  const folder = (id: string, parent: string | null) => ({ id, parent_id: parent, name: id }) as MediaFolder

  it('lists children under parents and shows orphans at the root', () => {
    const rows = flattenFolders([folder('child', 'root'), folder('root', null), folder('orphan', 'gone')])
    expect(rows.map((row) => [row.folder.id, row.depth])).toEqual([
      ['root', 0],
      ['child', 1],
      ['orphan', 0],
    ])
  })
})
