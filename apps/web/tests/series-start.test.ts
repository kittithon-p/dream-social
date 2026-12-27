import { describe, expect, it } from 'vitest'

import { suggestedStart, timeReasons } from '@/lib/pages/series'

import { allDicts } from './dicts'

// 23:30 UTC on Tuesday 22 December 2026: already Wednesday in Bangkok, still Tuesday in New York.
const now = new Date('2026-12-22T23:30:00Z')

describe('suggestedStart', () => {
  it('is tomorrow by the clock of the brand', () => {
    expect(suggestedStart(now, 'Asia/Bangkok')).toBe('2026-12-24')
    expect(suggestedStart(now, 'America/New_York')).toBe('2026-12-23')
  })

  it('is the next chosen weekday, a week ahead when only today is chosen', () => {
    expect(suggestedStart(now, 'Asia/Bangkok', [1])).toBe('2026-12-28')
    expect(suggestedStart(now, 'Asia/Bangkok', [3])).toBe('2026-12-30')
    expect(suggestedStart(now, 'Asia/Bangkok', [5, 0])).toBe('2026-12-25')
  })
})

describe('timeReasons', () => {
  it('gives a whole sentence without numbers for every rule, in every language', () => {
    for (const [code, dict] of Object.entries(allDicts)) {
      const reasons = timeReasons(dict)
      for (const rule of Object.keys(dict.ruleCodes)) {
        expect(reasons[rule], `${code} ${rule}`).toBeTruthy()
        expect(reasons[rule], `${code} ${rule}`).not.toMatch(/[{}]/)
      }
    }
  })
})
