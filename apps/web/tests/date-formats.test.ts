import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

import registry from '@/i18n/registry.json'
import { addDays, addMonths, dayForKey, fieldNames, formatFieldDate, monthValue, monthWeeks } from '@/lib/date-field'
import { formatClock, formatDateTime, formatPlainDate, formatPlainRange, weekdayHeads } from '@/lib/datetime'
import { intlLocale, type AppLocale } from '@/lib/i18n'
import { formatMessage } from '@/lib/i18n/message'

const LOCALES = registry.map((entry) => entry.code as AppLocale)
const server = (locale: string) => JSON.parse(readFileSync(join(__dirname, '../i18n/server', `${locale}.json`), 'utf8')) as Record<string, string>

/** The same steps as internal/locales/format.go. */
function serverText(locale: AppLocale, kind: 'datetime' | 'date' | 'time', at: Date): string {
  const layouts = server(locale)
  const names = (layouts['format.months'] ?? '').split('|')
  const two = (value: number) => String(value).padStart(2, '0')
  const values: Record<string, string> = {
    y: String(at.getUTCFullYear() + (locale === 'th' ? 543 : 0)),
    m: String(at.getUTCMonth() + 1),
    mon: names[at.getUTCMonth()] ?? '',
    d: String(at.getUTCDate()),
    hh: two(at.getUTCHours()),
    mm: two(at.getUTCMinutes()),
  }
  return (layouts[`format.${kind}`] ?? '').replace(/ ?[(（]\{zone\}[)）]/, '').replace(/\{(\w+)\}/g, (_, name: string) => values[name] ?? '')
}

describe.each(LOCALES)('dates in %s', (locale) => {
  it('are written by the server as the pages write them', () => {
    for (let month = 0; month < 12; month++) {
      const at = new Date(Date.UTC(2026, month, 7, 15, 6))
      for (const style of ['datetime', 'date', 'time'] as const) expect(serverText(locale, style, at)).toBe(formatDateTime(at, { locale, timeZone: 'UTC', style }))
    }
  })

  it('are the same inside a message as beside it', () => {
    const at = '2026-12-28T15:46:00Z'
    expect(formatMessage('{at, datetime}', { at }, intlLocale(locale), 'UTC')).toBe(formatDateTime(at, { locale, timeZone: 'UTC' }))
    expect(formatMessage('{day, date}', { day: '2026-12-28' }, intlLocale(locale), 'UTC')).toBe(formatPlainDate('2026-12-28', locale))
    expect(formatMessage('{from, time}', { from: '15:46' }, intlLocale(locale), 'UTC')).toBe(formatClock('15:46', locale))
  })

  it('use 24 hours, midnight included', () => {
    expect(formatClock('15:46', locale)).toMatch(/^15[:.]46$/)
    expect(formatClock('0:00', locale)).toMatch(/^00[:.]00$/)
  })

  it('are never bare numbers, also in a range', () => {
    const week = formatPlainRange('2026-12-28', '2027-01-03', locale)
    expect(week).not.toMatch(/\d+[/.-]\d+[/.-]\d+/)
    for (const part of ['28', '3']) expect(week).toContain(part)
    for (const text of [formatPlainDate('2026-12-28', locale), formatFieldDate('2026-12-28', locale)]) expect(text).not.toMatch(/\d+[/.-]\d+[/.-]\d+/)
  })

  it('tell the seven weekdays apart above a month', () => {
    const heads = weekdayHeads(locale, 1).map((day) => day.head)
    expect(new Set(heads).size).toBe(7)
    for (const head of heads) expect(head.length).toBeLessThanOrEqual(4)
  })

  it('have twelve different month names in a field, with the year as the field takes it', () => {
    const names = fieldNames(locale)
    expect(new Set(names.months).size).toBe(12)
    expect(names.year(2026)).toBe('2026')
    expect(names.thisMonth).not.toMatch(/\d/) // words, not "in 0 months"
    expect(formatFieldDate('2026-12-28', locale)).toContain('2026')
  })
})

describe('the month in a date field', () => {
  it('starts its weeks on the first day of the language', () => {
    expect(monthWeeks('2026-12-28', 1)[0]).toEqual([null, '2026-12-01', '2026-12-02', '2026-12-03', '2026-12-04', '2026-12-05', '2026-12-06'])
    expect(monthWeeks('2026-12-28', 0)[0]?.filter(Boolean)).toHaveLength(5)
    expect(monthWeeks('2027-02-14', 1).flat().filter(Boolean)).toHaveLength(28)
  })

  it('keeps the day of the month where the next month has it', () => {
    expect(addMonths('2027-01-31', 1)).toBe('2027-02-28')
    expect(addMonths('2026-12-28', 1)).toBe('2027-01-28')
    expect(addMonths('2028-02-29', -12)).toBe('2027-02-28')
    // The first centuries are not the last one, and the calendar ends with four digits.
    expect(addMonths('0001-01-01', 1)).toBe('0001-02-01')
    expect(addMonths('0099-12-31', 2)).toBe('0100-02-28')
    expect(addMonths('0001-01-15', -1)).toBe('0001-01-15')
    expect(addMonths('9999-12-31', 1)).toBe('9999-12-31')
    expect(addDays('9999-12-31', 1)).toBe('9999-12-31')
    expect(formatFieldDate('0001-02-03', 'en', 'date')).toBe('3 Feb 1')
    expect(monthWeeks('0004-02-01', 1).flat().filter(Boolean)).toHaveLength(29)
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01')
    expect([monthValue(2026, 1), monthValue(996, 12), monthValue(1, 2)]).toEqual(['2026-01', '0996-12', '0001-02'])
  })

  it('moves with the keys, the other way round in Arabic', () => {
    const move = (key: string, rtl = false, shift = false) => dayForKey('2026-12-30', key, { rtl, shift, firstDay: 1 })
    expect(move('ArrowRight')).toBe('2026-12-31')
    expect(move('ArrowRight', true)).toBe('2026-12-29')
    expect(move('ArrowDown')).toBe('2027-01-06')
    expect(move('Home')).toBe('2026-12-28')
    expect(move('End')).toBe('2027-01-03')
    expect(move('PageDown')).toBe('2027-01-30')
    expect(move('PageUp', false, true)).toBe('2025-12-30')
    expect(move('a')).toBeNull()
  })
})
