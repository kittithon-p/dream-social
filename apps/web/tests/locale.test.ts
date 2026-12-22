import { describe, expect, it } from 'vitest'

import { enDict } from './dicts'
import { accountGate } from '@/lib/composer/capabilities'
import { pickLocale } from '@/lib/locale'

describe('pickLocale', () => {
  it('keeps an explicit choice over the browser', () => {
    expect(pickLocale('en', 'th-TH')).toBe('en')
    expect(pickLocale('th', 'en-US')).toBe('th')
  })

  it('follows the most preferred supported browser language', () => {
    expect(pickLocale(undefined, 'th-TH,th;q=0.9,en;q=0.8')).toBe('th')
    expect(pickLocale(undefined, 'sv,en-US;q=0.7,th;q=0.9')).toBe('th')
    expect(pickLocale(undefined, 'en-GB,en;q=0.9')).toBe('en')
    expect(pickLocale('xx', 'sv-SE,sv;q=0.9')).toBe('en')
  })

  it('uses the product default without any hint', () => {
    expect(pickLocale(null, null)).toBe('en')
    expect(pickLocale(null, '*')).toBe('en')
  })
})

describe('account gate wording', () => {
  it('has no Thai in English', () => {
    const input = { matrix: null, kind: 'feed', mediaKinds: [], hasFirstComment: false, dict: enDict }
    for (const status of ['disabled', 'active'] as const) {
      const gate = accountGate({ provider: 'facebook', status, provider_available: true }, input)
      expect(gate.level).toBe('blocked')
      expect(gate.reason).not.toMatch(/[\u0e00-\u0e7f]/)
    }
  })
})
