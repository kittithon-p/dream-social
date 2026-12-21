import { describe, expect, it } from 'vitest'

import { formatDateTime, formatRelative, isValidTimeZone, monthGrid, safeTimeZone, zonedDateParts } from '@/lib/datetime'

describe('formatDateTime', () => {
  it('converts UTC to Asia/Bangkok (UTC+7) in Thai with the Gregorian year', () => {
    const value = '2026-12-21T17:30:00Z'
    const text = formatDateTime(value, { locale: 'th', timeZone: 'Asia/Bangkok' })
    expect(text).toContain('22')
    expect(text).toContain('2026')
    expect(text).toContain('00:30')
    expect(text).not.toContain('2569')
  })

  it('formats English in Asia/Bangkok', () => {
    expect(formatDateTime('2026-12-21T07:30:00Z', { locale: 'en', timeZone: 'Asia/Bangkok' })).toBe('21 Dec 2026, 14:30')
  })

  it('respects other zones', () => {
    expect(formatDateTime('2026-12-21T07:30:00Z', { locale: 'en', timeZone: 'UTC', style: 'time' })).toBe('07:30')
  })

  it('falls back to Asia/Bangkok for an invalid zone', () => {
    expect(formatDateTime('2026-12-21T07:30:00Z', { locale: 'en', timeZone: 'Not/AZone', style: 'time' })).toBe('14:30')
  })

  it('returns a dash for empty or invalid input', () => {
    expect(formatDateTime(null, { locale: 'th', timeZone: 'Asia/Bangkok' })).toBe('—')
    expect(formatDateTime('not-a-date', { locale: 'th', timeZone: 'Asia/Bangkok' })).toBe('—')
  })
})

describe('time zone helpers', () => {
  it('validates IANA zones', () => {
    expect(isValidTimeZone('Asia/Bangkok')).toBe(true)
    expect(isValidTimeZone('Mars/Base')).toBe(false)
    expect(isValidTimeZone('')).toBe(false)
    expect(safeTimeZone(undefined)).toBe('Asia/Bangkok')
  })

  it('computes the calendar date in a zone across the UTC day boundary', () => {
    const parts = zonedDateParts(new Date('2026-12-21T18:00:00Z'), 'Asia/Bangkok')
    expect(parts).toMatchObject({ year: 2026, month: 12, day: 22, weekday: 2 })
  })

  it('builds a Monday-first month grid with today marked', () => {
    const grid = monthGrid(new Date('2026-12-21T05:00:00Z'), 'Asia/Bangkok')
    expect(grid.year).toBe(2026)
    expect(grid.month).toBe(12)
    expect(grid.cells.length % 7).toBe(0)
    // 1 Dec 2026 is a Tuesday → one leading blank in a Monday-first grid.
    expect(grid.cells[0]?.day).toBeNull()
    expect(grid.cells[1]?.day).toBe(1)
    expect(grid.cells.filter((cell) => cell.isToday).map((cell) => cell.day)).toEqual([21])
  })
})

describe('formatRelative', () => {
  const now = new Date('2026-12-21T12:00:00Z')
  it('formats past and future offsets', () => {
    expect(formatRelative('2026-12-21T09:00:00Z', 'en', now)).toBe('3 hours ago')
    expect(formatRelative('2026-12-23T12:00:00Z', 'en', now)).toBe('in 2 days')
    expect(formatRelative('2026-12-21T09:00:00Z', 'th', now)).toContain('3')
  })
})
