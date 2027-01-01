import { intlLocale, type AppLocale } from '@/lib/i18n'
import { DATE_TIME_STYLES, type DateTimeStyle } from '@/lib/i18n/date-styles'

export type { DateTimeStyle } from '@/lib/i18n/date-styles'

export const DEFAULT_TIMEZONE = 'Asia/Bangkok'

const formatterCache = new Map<string, Intl.DateTimeFormat>()

/** True when `timeZone` is an IANA zone the runtime understands. */
export function isValidTimeZone(timeZone: string | null | undefined): timeZone is string {
  if (!timeZone) return false
  try {
    new Intl.DateTimeFormat('en-US', { timeZone })
    return true
  } catch {
    return false
  }
}

export function safeTimeZone(timeZone: string | null | undefined): string {
  return isValidTimeZone(timeZone) ? timeZone : DEFAULT_TIMEZONE
}

function formatter(locale: AppLocale, timeZone: string, options: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const zone = safeTimeZone(timeZone)
  const key = `${locale}|${zone}|${JSON.stringify(options)}`
  let cached = formatterCache.get(key)
  if (!cached) {
    cached = new Intl.DateTimeFormat(intlLocale(locale), { ...options, timeZone: zone })
    formatterCache.set(key, cached)
  }
  return cached
}

/**
 * The server and the browser draw the same date with their own copy of the language data, and the copies disagree
 * about which kind of space stands before a year or around a dash. A page drawn on the server would then not match
 * the browser that takes it over, so the spaces are written one way.
 */
function oneSpacing(text: string): string {
  return text.replaceAll('\u2009', ' ').replaceAll('\u202f', '\u00a0')
}

function toDate(value: string | Date): Date | null {
  const date = value instanceof Date ? value : new Date(value)
  return Number.isNaN(date.getTime()) ? null : date
}

/**
 * Formats an RFC 3339 UTC timestamp in the viewer's IANA time zone.
 * Returns '—' for empty or unparsable input so tables never show 'Invalid Date'.
 */
export function formatDateTime(
  value: string | Date | null | undefined,
  options: { locale: AppLocale; timeZone: string; style?: DateTimeStyle },
): string {
  if (value === null || value === undefined || value === '') return '—'
  const date = toDate(value)
  if (!date) return '—'
  const text = oneSpacing(formatter(options.locale, options.timeZone, DATE_TIME_STYLES[options.style ?? 'datetime']).format(date))
  return options.style === 'month-year' ? asHeading(text, options.locale) : text
}

/** A month standing alone is a heading, and starts with a capital where the language has them (Diciembre de 2026). */
export function asHeading(text: string, locale: AppLocale): string {
  return text.charAt(0).toLocaleUpperCase(intlLocale(locale)) + text.slice(1)
}

/** A wall-clock time (HH:MM, no zone) as the language writes it: 22:00, in Indonesian 22.00. */
export function formatClock(value: string, locale: AppLocale): string {
  const match = /^(\d{1,2}):(\d{2})/.exec(value)
  if (!match) return value
  return formatDateTime(new Date(Date.UTC(2026, 0, 1, Number(match[1]), Number(match[2]))), { locale, timeZone: 'UTC', style: 'time' })
}

/** Two calendar days (YYYY-MM-DD) as one range: 28 Dec 2026 – 3 Jan 2027. */
export function formatPlainRange(from: string, to: string, locale: AppLocale): string {
  const [start, end] = [new Date(`${from}T00:00:00Z`), new Date(`${to}T00:00:00Z`)]
  if (from === to) return formatPlainDate(from, locale)
  const format = formatter(locale, 'UTC', DATE_TIME_STYLES.date)
  const parts = format.formatRangeToParts(start, end)
  const text = oneSpacing(parts.map((part) => part.value).join(''))
  // Chinese and Japanese ranges over a month's end come out as 2026/12/28, unlike every other date on the page.
  if (!/\d\/\d/.test(text)) return text
  const separator = parts.find((part) => part.source === 'shared' && part.type === 'literal')?.value ?? ' – '
  return oneSpacing(format.format(start) + separator + format.format(end))
}

/** Machine-readable value for <time dateTime>. */
export function isoOrUndefined(value: string | null | undefined): string | undefined {
  if (!value) return undefined
  const date = toDate(value)
  return date ? date.toISOString() : undefined
}

const RELATIVE_UNITS: Array<[Intl.RelativeTimeFormatUnit, number]> = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['week', 7 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
  ['second', 1],
]

/** Human relative time such as “3 ชั่วโมงที่ผ่านมา” / “in 2 days”. */
export function formatRelative(value: string | Date | null | undefined, locale: AppLocale, now: Date = new Date()): string {
  if (value === null || value === undefined || value === '') return '—'
  const date = toDate(value)
  if (!date) return '—'
  const diffSeconds = Math.round((date.getTime() - now.getTime()) / 1000)
  const abs = Math.abs(diffSeconds)
  const rtf = new Intl.RelativeTimeFormat(intlLocale(locale), { numeric: 'auto' })
  if (abs < 45) return rtf.format(0, 'second')
  for (const [unit, seconds] of RELATIVE_UNITS) {
    if (abs >= seconds || unit === 'second') return rtf.format(Math.round(diffSeconds / seconds), unit)
  }
  return rtf.format(diffSeconds, 'second')
}

export interface ZonedParts {
  year: number
  month: number
  day: number
  weekday: number
}

const WEEKDAY_INDEX: Record<string, number> = { Sun: 0, Mon: 1, Tue: 2, Wed: 3, Thu: 4, Fri: 5, Sat: 6 }

/** Calendar date (year, month 1-12, day, weekday 0=Sunday) of an instant in a time zone. */
export function zonedDateParts(value: Date, timeZone: string): ZonedParts {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: safeTimeZone(timeZone),
    year: 'numeric',
    month: 'numeric',
    day: 'numeric',
    weekday: 'short',
  }).formatToParts(value)
  const get = (type: Intl.DateTimeFormatPartTypes) => parts.find((part) => part.type === type)?.value ?? ''
  return {
    year: Number(get('year')),
    month: Number(get('month')),
    day: Number(get('day')),
    weekday: WEEKDAY_INDEX[get('weekday')] ?? 0,
  }
}

export interface MonthCell {
  day: number | null
  isToday: boolean
}

/** Grid of the month containing `now` in `timeZone` (for the mini calendar); weeks start on `firstDay` (0 = Sunday). */
export function monthGrid(now: Date, timeZone: string, firstDay = 1): { year: number; month: number; cells: MonthCell[] } {
  const today = zonedDateParts(now, timeZone)
  return { year: today.year, month: today.month, cells: monthDays(today.year, today.month, firstDay).map((day) => ({ day, isToday: day === today.day })) }
}

/**
 * The heads of a month grid, starting on firstDay (0 is Sunday). Single letters where they tell the days apart,
 * otherwise the short names: M T W T F S S says neither which T nor which S.
 */
export function weekdayHeads(locale: AppLocale, firstDay: number): { head: string; long: string }[] {
  // 4 January 2026 was a Sunday.
  const days = Array.from({ length: 7 }, (_, index) => new Date(Date.UTC(2026, 0, 4 + firstDay + index)))
  const names = (weekday: 'narrow' | 'short' | 'long') => days.map((day) => new Intl.DateTimeFormat(intlLocale(locale), { weekday, timeZone: 'UTC' }).format(day))
  const [narrow, short, long] = [names('narrow'), names('short'), names('long')]
  const heads = new Set(narrow).size === 7 ? narrow : short.map((name) => name.replace(/\.$/, ''))
  return heads.map((head, index) => ({ head, long: long[index] ?? head }))
}

/** Midnight UTC of a day; the month counts from 0 like in Date.UTC, which takes the years 0 to 99 for 1900 to 1999. */
export function utcDay(year: number, month: number, day: number): Date {
  const date = new Date(0)
  date.setUTCFullYear(year, month, day)
  return date
}

/** The days of a month (1-12) in full weeks starting on `firstDay`; null pads the first and the last week. */
export function monthDays(year: number, month: number, firstDay: number): (number | null)[] {
  const firstWeekday = utcDay(year, month - 1, 1).getUTCDay()
  const daysInMonth = utcDay(year, month, 0).getUTCDate()
  const leading = (firstWeekday - firstDay + 7) % 7
  return Array.from({ length: Math.ceil((leading + daysInMonth) / 7) * 7 }, (_, index) => {
    const day = index - leading + 1
    return day >= 1 && day <= daysInMonth ? day : null
  })
}

let timeZoneList: string[] | null = null

/** IANA time zones supported by the runtime, with Asia/Bangkok and UTC guaranteed. */
export function listTimeZones(): string[] {
  if (timeZoneList) return timeZoneList
  let zones: string[] = []
  try {
    zones = Intl.supportedValuesOf('timeZone')
  } catch {
    zones = []
  }
  const set = new Set([DEFAULT_TIMEZONE, 'UTC', ...zones])
  timeZoneList = Array.from(set).sort((a, b) => a.localeCompare(b))
  return timeZoneList
}

/**
 * Displayed years follow the UI language (พ.ศ. in Thai, ค.ศ. in English). Values held in inputs and sent to
 * the API are always Gregorian ISO strings; this formats such a date-only value for reading.
 */
export function formatPlainDate(value: string | null | undefined, locale: AppLocale, style: DateTimeStyle = 'date'): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value ?? '')
  if (!match) return value || '—'
  const date = utcDay(Number(match[1]), Number(match[2]) - 1, Number(match[3]))
  return formatDateTime(date, { locale, timeZone: 'UTC', style })
}

/** A year this large in a value is a Buddhist year sent where a Gregorian one belongs (2569 for 2026), or one far too late. */
export function isBuddhistEraInput(value: string | null | undefined): boolean {
  const year = /^(\d{4,6})-/.exec(value ?? '')?.[1]
  return year !== undefined && Number(year) >= 2400
}
