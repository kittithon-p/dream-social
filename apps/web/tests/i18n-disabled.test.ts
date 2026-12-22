import { describe, expect, it, vi } from 'vitest'

import { isLocaleCode, matchLocale, pickerLocales } from '@/lib/i18n'
import { pickLocale } from '@/lib/locale'

// Every real language may be enabled, so the rule is checked against a made-up registry.
vi.mock('@/i18n/registry.json', () => {
  const entry = (code: string, enabled: boolean) => ({ code, name: code, dir: 'ltr', fallback: 'en', intl: code, calendar: code, enabled, status: 'partial' })
  return { default: [entry('en', true), entry('th', true), entry('fr', false)] }
})

describe('a language that is not enabled', () => {
  it('is never offered, matched or accepted', () => {
    expect(isLocaleCode('fr')).toBe(false)
    expect(matchLocale('fr-FR')).toBeNull()
    expect(pickLocale('fr', 'fr,th;q=0.5')).toBe('th')
    expect(pickerLocales().map((item) => item.code)).not.toContain('fr')
  })
})
