import { formatPlainDate, monthDays, utcDay, type DateTimeStyle } from '@/lib/datetime'
import { intlLocale, type AppLocale } from '@/lib/i18n'
import { DATE_TIME_STYLES } from '@/lib/i18n/date-styles'

/**
 * What a date field shows. Its value is always a Gregorian ISO string (YYYY-MM-DD), whatever the reader sees.
 */

/** Date fields show Gregorian years in every language; in Thai a hint under the field gives the same day in พ.ศ. */
export function fieldIntl(locale: AppLocale): string {
  return new Intl.Locale(intlLocale(locale), { calendar: 'gregory' }).toString()
}

const utc = (day: string) => new Date(`${day}T00:00:00Z`)
const iso = (date: Date) => date.toISOString().slice(0, 10)
const isDay = (value: string) => /^\d{4}-\d{2}-\d{2}$/.test(value) && !Number.isNaN(utc(value).getTime())

export function formatFieldDate(value: string, locale: AppLocale, style: DateTimeStyle = 'date'): string {
  if (!isDay(value)) return formatPlainDate(value, locale, style)
  return new Intl.DateTimeFormat(fieldIntl(locale), { ...DATE_TIME_STYLES[style], timeZone: 'UTC' }).format(utc(value))
}

/** A date is written with four digits for the year: the first and the last of them are where the calendar ends. */
export const FIRST_YEAR = 1
export const LAST_YEAR = 9999
const within = (date: Date, otherwise: string) => (date.getUTCFullYear() >= FIRST_YEAR && date.getUTCFullYear() <= LAST_YEAR ? iso(date) : otherwise)

export function addDays(day: string, count: number): string {
  const date = utc(day)
  date.setUTCDate(date.getUTCDate() + count)
  return within(date, day)
}

/** The same day of another month, or that month's last day when it is shorter. */
export function addMonths(day: string, count: number): string {
  const date = utc(day)
  const target = utcDay(date.getUTCFullYear(), date.getUTCMonth() + count, 1)
  const last = utcDay(target.getUTCFullYear(), target.getUTCMonth() + 1, 0).getUTCDate()
  target.setUTCDate(Math.min(date.getUTCDate(), last))
  return within(target, day)
}

/** The value of a month field, YYYY-MM. */
export function monthValue(year: number, month: number): string {
  return `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}`
}

/** The weeks of the month `day` is in, as ISO days; null before the first and after the last. */
export function monthWeeks(day: string, firstDay: number): (string | null)[][] {
  const days = monthDays(Number(day.slice(0, 4)), Number(day.slice(5, 7)), firstDay).map((n) => (n === null ? null : `${day.slice(0, 8)}${String(n).padStart(2, '0')}`))
  return Array.from({ length: days.length / 7 }, (_, week) => days.slice(week * 7, week * 7 + 7))
}

/** The day a key moves to in the month grid, or null for a key it does not use. */
export function dayForKey(day: string, key: string, options: { rtl: boolean; shift: boolean; firstDay: number }): string | null {
  const intoWeek = (utc(day).getUTCDay() - options.firstDay + 7) % 7
  switch (key) {
    case 'ArrowLeft':
      return addDays(day, options.rtl ? 1 : -1)
    case 'ArrowRight':
      return addDays(day, options.rtl ? -1 : 1)
    case 'ArrowUp':
      return addDays(day, -7)
    case 'ArrowDown':
      return addDays(day, 7)
    case 'Home':
      return addDays(day, -intoWeek)
    case 'End':
      return addDays(day, 6 - intoWeek)
    case 'PageUp':
      return addMonths(day, options.shift ? -12 : -1)
    case 'PageDown':
      return addMonths(day, options.shift ? 12 : 1)
  }
  return null
}

/** Names for the month and year lists, in the order the language writes them, and for the parts of a time. */
export function fieldNames(locale: AppLocale) {
  const intl = fieldIntl(locale)
  const month = new Intl.DateTimeFormat(intl, { month: 'long', timeZone: 'UTC' })
  const year = new Intl.DateTimeFormat(intl, { year: 'numeric', timeZone: 'UTC' })
  const parts = new Intl.DateTimeFormat(intl, { month: 'long', year: 'numeric', timeZone: 'UTC' }).formatToParts(utc('2026-01-15')).map((part) => part.type)
  const clock = new Intl.DateTimeFormat(intl, DATE_TIME_STYLES.time).formatToParts(utc('2026-01-15'))
  const words = new Intl.DisplayNames(intl, { type: 'dateTimeField' })
  const relative = new Intl.RelativeTimeFormat(intl, { numeric: 'auto' })
  return {
    months: Array.from({ length: 12 }, (_, index) => month.format(new Date(Date.UTC(2026, index, 15)))),
    // Without the era or the 年 that some languages add.
    year: (value: number) => year.formatToParts(utcDay(value, 5, 15)).find((part) => part.type === 'year')?.value ?? String(value),
    yearFirst: parts.indexOf('year') < parts.indexOf('month'),
    timeSeparator: clock.find((part) => part.type === 'literal')?.value ?? ':',
    thisMonth: relative.format(0, 'month'),
    word: (field: 'year' | 'month' | 'hour' | 'minute') => words.of(field) ?? field,
  }
}
