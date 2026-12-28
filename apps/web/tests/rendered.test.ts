import { describe, expect, it } from 'vitest'

import type { RenderedTarget, VersionMedia } from '@/lib/api/content-schemas'
import { groupRendered, linkLeftOut, mediaDiffer, mediaOf, sentSettings } from '@/lib/composer/rendered'

const target = (id: string, more: Partial<RenderedTarget> = {}): RenderedTarget => ({
  social_account_id: id, account_name: id, provider: 'mock', content_format: 'feed', caption: 'Hello', first_comment: '', link_url: '', char_count: 5, char_limit: 100, count_method: 'graphemes', hashtag_count: 0, media_ids: ['a'], options: {}, issues: [], ...more,
})
const names = (groups: RenderedTarget[][]) => groups.map((group) => group.map((entry) => entry.social_account_id))

const picture = (id: string, account: string | null, alt = '') => ({ media_asset_id: id, target_social_account_id: account, position: 0, alt_text: alt }) as VersionMedia

describe('what a version sends to each account', () => {
  it('shows accounts that get the same post once, in their order', () => {
    expect(names(groupRendered([target('1'), target('2', { caption: 'Other' }), target('3')], []))).toEqual([['1', '3'], ['2']])
    expect(groupRendered([], [])).toEqual([])
  })

  it('keeps accounts apart when anything differs', () => {
    for (const more of [{ caption: 'x' }, { first_comment: 'x' }, { link_url: 'https://example.com' }, { media_ids: ['b'] }, { options: { privacy_level: 'public' } }]) expect(groupRendered([target('1'), target('2', more)], [])).toHaveLength(2)
  })

  it('keeps accounts apart that describe the same picture differently', () => {
    const media = [picture('a', null, 'Shared'), picture('a', '2', 'For this account')]
    const groups = groupRendered([target('1'), target('2'), target('3')], media)
    expect(names(groups)).toEqual([['1', '3'], ['2']])
    expect(mediaDiffer(groups, media)).toBe(true)
    const same = [picture('a', null, 'Shared'), picture('a', '2', 'Shared')]
    expect(groupRendered([target('1'), target('2')], same)).toHaveLength(1)
  })

  it('lists the settings of an account, without the link that is shown already', () => {
    expect(sentSettings({ options: { title: 'Mine', cta_url: 'https://example.com/b', tags: ['a', 'b'], made_for_kids: false, board_id: '', category_id: null } })).toEqual([['made_for_kids', 'false'], ['tags', '["a","b"]'], ['title', 'Mine']])
  })

  it('says when the link does not reach an account', () => {
    const link = 'https://example.com/a'
    const media = [picture('a', '2')]
    const reaches = (id: string, provider: string, caption = 'Hello') => !linkLeftOut(target(id, { provider, caption, link_url: link }), media)
    for (const provider of ['pinterest', 'google_business', 'x', 'line_oa', 'facebook']) expect(reaches('1', provider), provider).toBe(true)
    for (const provider of ['instagram', 'tiktok']) expect(reaches('1', provider), provider).toBe(false)
    // Facebook attaches no link to a post with a picture, but one written in the text is there.
    expect(reaches('2', 'facebook')).toBe(false)
    expect(reaches('2', 'facebook', `Read ${link}`)).toBe(true)
    expect(linkLeftOut(target('1', { provider: 'instagram' }), media)).toBe(false)
    expect(names(groupRendered([target('1', { provider: 'facebook', link_url: link }), target('3', { provider: 'instagram', link_url: link })], []))).toEqual([['1'], ['3']])
  })

  it('shows the pictures of an account instead of the shared ones', () => {
    const media = [picture('a', null), picture('b', '1')]
    const ids = (id?: string) => mediaOf(id ? target(id) : undefined, media).map((item) => item.media_asset_id)
    expect(ids('1')).toEqual(['b'])
    expect(ids('2')).toEqual(['a'])
    expect(ids()).toEqual(['a'])
  })

  it('knows when the pictures differ', () => {
    expect(mediaDiffer(groupRendered([target('1'), target('2', { caption: 'x' })], []), [])).toBe(false)
    expect(mediaDiffer(groupRendered([target('1'), target('2', { media_ids: [] })], []), [])).toBe(true)
    expect(mediaDiffer([], [])).toBe(false)
  })
})
