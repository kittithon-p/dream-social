import { readFileSync } from 'node:fs'

import { describe, expect, it } from 'vitest'

import { familyOf, groupAccounts, orderForConnecting } from '@/lib/pages/platform-apps'

describe('platform apps', () => {
  it('keeps the set-up form, with what it just reported, when the list is read again after saving', () => {
    const dialog = readFileSync(new URL('../components/social/setup-app-dialog.tsx', import.meta.url), 'utf8')
    expect(dialog).toContain('<KeysForm key={scope} ')
  })

  it('knows which app a platform connects through', () => {
    expect(familyOf('facebook')).toBe('meta')
    expect(familyOf('instagram')).toBe('meta')
    expect(familyOf('youtube_shorts')).toBe('youtube')
    expect(familyOf('tiktok')).toBe('tiktok')
  })

  it('offers what needs no app first, and no platform twice', () => {
    expect(orderForConnecting(['x', 'youtube_shorts', 'youtube', 'mock', 'mastodon', 'bluesky', 'facebook', 'line_oa'])).toEqual(['bluesky', 'line_oa', 'mastodon', 'facebook', 'x', 'youtube'])
  })

  it('gathers several accounts of one platform', () => {
    const groups = groupAccounts([{ provider: 'facebook', id: 1 }, { provider: 'x', id: 2 }, { provider: 'facebook', id: 3 }])
    expect(groups.map((group) => [group.provider, group.accounts.length])).toEqual([['facebook', 2], ['x', 1]])
  })
})
