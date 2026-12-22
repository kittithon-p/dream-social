import { intlLocale, type AppLocale } from '@/lib/i18n'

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

function toDate(value: string | Date): Date | null {
  const date = value instanceof Date ? value : new Date(value)
  return Number.isNaN(date.getTime()) ? null : date
}

export type DateTimeStyle = 'datetime' | 'date' | 'time' | 'long-date' | 'weekday-date' | 'month-year'

const STYLE_OPTIONS: Record<DateTimeStyle, Intl.DateTimeFormatOptions> = {
  datetime: { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' },
  date: { day: 'numeric', month: 'short', year: 'numeric' },
  time: { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' },
  'long-date': { day: 'numeric', month: 'long', year: 'numeric' },
  'weekday-date': { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' },
  'month-year': { month: 'long', year: 'numeric' },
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
  return formatter(options.locale, options.timeZone, STYLE_OPTIONS[options.style ?? 'datetime']).format(date)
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
  const firstWeekday = new Date(Date.UTC(today.year, today.month - 1, 1)).getUTCDay()
  const daysInMonth = new Date(Date.UTC(today.year, today.month, 0)).getUTCDate()
  const leading = (firstWeekday - firstDay + 7) % 7
  const cells: MonthCell[] = []
  for (let i = 0; i < leading; i += 1) cells.push({ day: null, isToday: false })
  for (let day = 1; day <= daysInMonth; day += 1) cells.push({ day, isToday: day === today.day })
  while (cells.length % 7 !== 0) cells.push({ day: null, isToday: false })
  return { year: today.year, month: today.month, cells }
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
  const date = new Date(Date.UTC(Number(match[1]), Number(match[2]) - 1, Number(match[3])))
  return formatDateTime(date, { locale, timeZone: 'UTC', style })
}

/** A year this large in a date input is a Buddhist year typed into a Gregorian field (2569 for 2026). */
export function isBuddhistEraInput(value: string | null | undefined): boolean {
  const year = /^(\d{4,6})-/.exec(value ?? '')?.[1]
  return year !== undefined && Number(year) >= 2400
}
