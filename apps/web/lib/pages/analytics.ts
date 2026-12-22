import type { AccountDay } from '@/lib/api/analytics'
import { zonedDateParts } from '@/lib/datetime'

const pad = (value: number) => String(value).padStart(2, '0')

/** The last `days` days ending today in `timeZone`, as Gregorian dates for the API. */
export function lastDays(now: Date, timeZone: string, days = 30): { from: string; to: string } {
  const { year, month, day } = zonedDateParts(now, timeZone)
  const iso = (date: Date) => `${date.getUTCFullYear()}-${pad(date.getUTCMonth() + 1)}-${pad(date.getUTCDate())}`
  const end = new Date(Date.UTC(year, month - 1, day))
  return { from: iso(new Date(end.getTime() - (days - 1) * 86_400_000)), to: iso(end) }
}

/** Relative change, or null when either side is unknown or there is nothing to compare with. */
export function change(current: number | null | undefined, previous: number | null | undefined): number | null {
  if (current === null || current === undefined || !previous || previous < 0) return null
  return (current - previous) / previous
}

/** Latest row of each account. */
export function latestByAccount(days: readonly AccountDay[]): AccountDay[] {
  const latest = new Map<string, AccountDay>()
  for (const day of days) {
    const known = latest.get(day.social_account_id)
    if (!known || day.date > known.date) latest.set(day.social_account_id, day)
  }
  return [...latest.values()].sort((a, b) => a.account_name.localeCompare(b.account_name))
}
