import type { CalendarItem, QueueItem, SocialAccount } from '@/lib/api/content-schemas'
import { zonedDateParts } from '@/lib/datetime'
import { zonedLocalToUtc } from '@/lib/composer/schedule'

const pad = (value: number) => String(value).padStart(2, '0')

/** UTC bounds [from, to) of the month containing `now` in `timeZone`. */
export function monthRange(now: Date, timeZone: string): { from: string; to: string } {
  const { year, month } = zonedDateParts(now, timeZone)
  const nextYear = month === 12 ? year + 1 : year
  const nextMonth = month === 12 ? 1 : month + 1
  return {
    from: zonedLocalToUtc(`${year}-${pad(month)}-01`, '00:00', timeZone) ?? now.toISOString(),
    to: zonedLocalToUtc(`${nextYear}-${pad(nextMonth)}-01`, '00:00', timeZone) ?? now.toISOString(),
  }
}

/** Day of month (viewer zone) of an instant; only meaningful within one month. */
export function dayOfMonth(instant: string, timeZone: string): number {
  return zonedDateParts(new Date(instant), timeZone).day
}

/** Calendar items that still count for their day: a cancelled destination is not going out. */
export function liveItems(items: readonly CalendarItem[]): CalendarItem[] {
  return items.filter((item) => item.status !== 'CANCELLED')
}

/** The earliest queue item still ahead of `now` that is actually going to run. */
export function nextScheduled(items: readonly QueueItem[], now: Date): QueueItem | null {
  let best: QueueItem | null = null
  for (const item of items) {
    if (!item.scheduled_at || item.status === 'PAUSED' || Date.parse(item.scheduled_at) < now.getTime()) continue
    if (!best?.scheduled_at || Date.parse(item.scheduled_at) < Date.parse(best.scheduled_at)) best = item
  }
  return best
}

/** Accounts that cannot publish right now or need the owner's attention. */
export function unhealthyAccounts(accounts: readonly SocialAccount[]): SocialAccount[] {
  return accounts.filter((account) => account.status !== 'active' || !account.provider_available)
}

/** Accounts with a token expiry, soonest first. */
export function byTokenExpiry(accounts: readonly SocialAccount[]): { account: SocialAccount; expiresAt: string }[] {
  return accounts
    .flatMap((account) => (account.credential?.expires_at ? [{ account, expiresAt: account.credential.expires_at }] : []))
    .sort((a, b) => Date.parse(a.expiresAt) - Date.parse(b.expiresAt))
}
