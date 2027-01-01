import { describe, expect, it } from 'vitest'

import { networkOf, providerLabel, sameAccountTwice, withoutFirstComment } from '@/lib/composer/capabilities'
import { countCaption, limitFor } from '@/lib/composer/counting'
import { renderForProvider } from '@/lib/composer/render'
import { familyOf, NO_APP_PROVIDERS, orderForConnecting, splitRelayed } from '@/lib/pages/platform-apps'
import { connectCandidateSchema } from '@/lib/api/content-schemas'
import { isDirectProvider, missingFields, unavailableText } from '@/lib/pages/social'

import { allDicts, enDict, thDict } from './dicts'

describe('Instagram through Buffer', () => {
  it('has its own name, in the language of the person', () => {
    expect(providerLabel('buffer_ig', enDict)).toBe('Instagram through Buffer')
    expect(providerLabel('buffer_ig', thDict)).not.toBe('Instagram through Buffer')
    for (const [code, dict] of Object.entries(allDicts)) {
      expect(providerLabel('buffer_ig', dict), code).toContain('Buffer')
      expect(providerLabel('buffer_ig', dict), code).toContain('Instagram')
      expect(providerLabel('instagram', dict), code).toBe('Instagram')
    }
  })

  it('follows the rules of Instagram, with the count Buffer makes', () => {
    expect(networkOf('buffer_ig')).toBe('instagram')
    expect(networkOf('instagram')).toBe('instagram')
    expect(networkOf('x')).toBe('x')
    expect(limitFor('buffer_ig', 'feed')).toEqual({ max: 2200, method: 'utf16 (line break = 2)' })
    // One emoji is two units, and every line break counts as two.
    expect(countCaption('buffer_ig', 'feed', 'a\nb😀\nc').count).toBe(9)
    expect(countCaption('instagram', 'feed', 'a\nb😀\nc').count).toBe(6)
    for (const [code, dict] of Object.entries(allDicts)) {
      expect(dict.composer.countMethods['utf16 (line break = 2)'], code).toBeTruthy()
    }
  })

  it('names Instagram as the source of its link, and keeps its own caption', () => {
    const input = { caption: 'main', firstComment: '', linkUrl: 'https://example.com/', utm: { utm_campaign: 'c' }, hashtags: [], overrides: { instagram: { caption: 'for instagram' }, buffer_ig: { caption: 'for buffer' } } }
    const rendered = renderForProvider(input, 'buffer_ig', 'feed')
    expect(rendered.linkUrl).toContain('utm_source=instagram')
    expect(rendered.caption).toBe('for buffer')
  })

  it('takes no first comment, also before the platform list is read', () => {
    expect(withoutFirstComment(null, ['instagram', 'buffer_ig'], 'image', enDict)).toEqual(['buffer_ig'])
  })

  it('warns when one Instagram account is chosen both directly and through Buffer', () => {
    const direct = { id: 'd', provider: 'instagram', display_name: 'Shop', username: 'Shop.TH', external_account_id: '1784', network_account_id: null }
    const sameId = { id: 'b', provider: 'buffer_ig', display_name: 'Shop by id', username: 'renamed', external_account_id: 'chan1', network_account_id: '1784' }
    const sameName = { id: 'n', provider: 'buffer_ig', display_name: 'Shop by name', username: '@shop.th', external_account_id: 'chan2', network_account_id: null }
    const other = { id: 'o', provider: 'buffer_ig', display_name: 'Other', username: 'other', external_account_id: 'chan3', network_account_id: '99' }
    const all = [direct, sameId, sameName, other]
    expect(sameAccountTwice(all, ['d', 'b', 'n', 'o'])).toEqual(['Shop by id', 'Shop by name'])
    expect(sameAccountTwice(all, ['b', 'n', 'o'])).toEqual([])
    expect(sameAccountTwice(all, ['d', 'o'])).toEqual([])
    // Two accounts that carry no name and no id are not the same for that.
    expect(sameAccountTwice([{ ...direct, username: null }, { ...other, username: null, network_account_id: null }], ['d', 'o'])).toEqual([])
    for (const [code, dict] of Object.entries(allDicts)) expect(dict.composer.sameAccountTwice, code).toContain('{accounts}')
  })

  it('says why a personal profile cannot be chosen', () => {
    const candidate = connectCandidateSchema.parse({ external_account_id: 'ch2', unavailable_reason: 'buffer_personal_profile' })
    expect(unavailableText(candidate, enDict)).toContain('reminder')
    expect(unavailableText(connectCandidateSchema.parse({ external_account_id: 'ch1' }), enDict)).toBeNull()
    for (const [code, dict] of Object.entries(allDicts)) {
      const text = unavailableText(candidate, dict)
      expect(text, code).toContain('Buffer')
      expect(text, code).toContain('Instagram')
    }
  })

  it('is connected with a typed key, apart from the direct channels', () => {
    expect(isDirectProvider('buffer_ig')).toBe(true)
    expect(missingFields('buffer_ig', {})).toEqual(['api_key'])
    expect(NO_APP_PROVIDERS).toContain('buffer_ig')
    expect(familyOf('buffer_ig')).toBe('buffer_ig')
    expect(splitRelayed(orderForConnecting(['instagram', 'buffer_ig', 'bluesky', 'x']))).toEqual({ direct: ['bluesky', 'instagram', 'x'], relayed: ['buffer_ig'] })
  })
})
