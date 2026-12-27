import { describe, expect, it } from 'vitest'

import type { RenderedTarget, VersionMedia } from '@/lib/api/content-schemas'
import { groupRendered, mediaDiffer, mediaOf } from '@/lib/composer/rendered'

const target = (id: string, more: Partial<RenderedTarget> = {}): RenderedTarget => ({
  social_account_id: id, account_name: id, provider: 'mock', content_format: 'feed', caption: 'Hello', first_comment: '', link_url: '', char_count: 5, char_limit: 100, count_method: 'graphemes', hashtag_count: 0, media_ids: ['a'], issues: [], ...more,
})
const names = (groups: RenderedTarget[][]) => groups.map((group) => group.map((entry) => entry.social_account_id))

describe('what a version sends to each account', () => {
  it('shows accounts that get the same post once, in their order', () => {
    expect(names(groupRendered([target('1'), target('2', { caption: 'Other' }), target('3')]))).toEqual([['1', '3'], ['2']])
    expect(groupRendered([])).toEqual([])
  })

  it('keeps accounts apart when anything differs', () => {
    for (const more of [{ caption: 'x' }, { first_comment: 'x' }, { link_url: 'https://example.com' }, { media_ids: ['b'] }]) expect(groupRendered([target('1'), target('2', more)])).toHaveLength(2)
  })

  it('shows the pictures of an account instead of the shared ones', () => {
    const picture = (id: string, account: string | null) => ({ media_asset_id: id, target_social_account_id: account, position: 0 }) as VersionMedia
    const media = [picture('a', null), picture('b', '1')]
    const ids = (id?: string) => mediaOf(id ? target(id) : undefined, media).map((item) => item.media_asset_id)
    expect(ids('1')).toEqual(['b'])
    expect(ids('2')).toEqual(['a'])
    expect(ids()).toEqual(['a'])
  })

  it('knows when the pictures differ', () => {
    expect(mediaDiffer(groupRendered([target('1'), target('2', { caption: 'x' })]))).toBe(false)
    expect(mediaDiffer(groupRendered([target('1'), target('2', { media_ids: [] })]))).toBe(true)
    expect(mediaDiffer([])).toBe(false)
  })
})
