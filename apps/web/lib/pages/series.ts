import type { Dictionary } from '@/lib/i18n'

/** What a refused or skipped time says in a list. The rule's own sentence needs numbers that are not known there. */
export function timeReasons(dict: Dictionary): Record<string, string> {
  return { ...dict.ruleCodes, ...dict.series.reasons }
}

/**
 * The first day a new series is offered: tomorrow as the brand's clock counts, or the next day after today that is one
 * of the chosen weekdays (0 = Sunday, as the API counts). Returned as YYYY-MM-DD.
 */
export function suggestedStart(now: Date, timeZone: string, weekdays: readonly number[] = []): string {
  const today = new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now)
  const day = new Date(`${today}T00:00:00Z`)
  do day.setUTCDate(day.getUTCDate() + 1)
  while (weekdays.length > 0 && !weekdays.includes(day.getUTCDay()))
  return day.toISOString().slice(0, 10)
}
