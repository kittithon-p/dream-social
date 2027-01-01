import { Temporal } from 'temporal-polyfill'

import { isBuddhistEraInput, safeTimeZone } from '@/lib/datetime'

/** Scheduling helpers: local wall-clock time in the viewer's IANA zone ⇄ RFC 3339 UTC sent to the API. */

export type ScheduleMode = 'at' | 'queue' | 'next_slot'

export type SchedulePayload = { mode: 'at'; at: string } | { mode: 'queue' } | { mode: 'next_slot' }

const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/
const TIME_PATTERN = /^([01]\d|2[0-3]):[0-5]\d$/

/**
 * Converts a local date (YYYY-MM-DD) and time (HH:MM) in `timeZone` to an RFC 3339 UTC instant
 * (e.g. 2026-12-22 09:00 Asia/Bangkok → 2026-12-22T02:00:00Z). DST gaps resolve forward ('compatible').
 * Returns null for malformed input.
 */
export function zonedLocalToUtc(date: string, time: string, timeZone: string): string | null {
  if (!DATE_PATTERN.test(date) || !TIME_PATTERN.test(time)) return null
  try {
    const local = Temporal.PlainDateTime.from(`${date}T${time}`, { overflow: 'reject' })
    const zoned = local.toZonedDateTime(safeTimeZone(timeZone), { disambiguation: 'compatible' })
    return zoned.toInstant().toString({ smallestUnit: 'second' })
  } catch {
    return null
  }
}

/** Splits an instant into the local date and time in `timeZone` (for form defaults and reschedule dialogs). */
export function utcToZonedLocal(value: string | Date, timeZone: string): { date: string; time: string } | null {
  const epoch = value instanceof Date ? value.getTime() : Date.parse(value)
  if (Number.isNaN(epoch)) return null
  const zoned = Temporal.Instant.fromEpochMilliseconds(epoch).toZonedDateTimeISO(safeTimeZone(timeZone))
  const pad = (n: number) => String(n).padStart(2, '0')
  return {
    date: `${zoned.year}-${pad(zoned.month)}-${pad(zoned.day)}`,
    time: `${pad(zoned.hour)}:${pad(zoned.minute)}`,
  }
}

/** Default slot for the schedule form: the next full hour at least 30 minutes from now, on the clock of `timeZone`. */
export function defaultScheduleSlot(now: Date, timeZone: string): { date: string; time: string } {
  const earliest = Temporal.Instant.fromEpochMilliseconds(now.getTime() + 30 * 60_000).toZonedDateTimeISO(safeTimeZone(timeZone))
  const target = earliest.round({ smallestUnit: 'hour', roundingMode: 'trunc' }).add({ hours: 1 })
  return utcToZonedLocal(target.toInstant().toString(), timeZone) ?? { date: '', time: '' }
}

export type ScheduleInputError = 'date_required' | 'time_required' | 'invalid' | 'in_past' | 'buddhist_year'

export interface ScheduleFormValue {
  mode: ScheduleMode
  date?: string
  time?: string
  timeZone: string
}

/** Builds the POST /posts/{id}/schedule body, converting local time to UTC. `now` enables a past-time check. */
export function buildSchedulePayload(
  value: ScheduleFormValue,
  now: Date = new Date(),
): { ok: true; payload: SchedulePayload } | { ok: false; error: ScheduleInputError } {
  if (value.mode === 'queue') return { ok: true, payload: { mode: 'queue' } }
  if (value.mode === 'next_slot') return { ok: true, payload: { mode: 'next_slot' } }
  if (!value.date) return { ok: false, error: 'date_required' }
  if (!value.time) return { ok: false, error: 'time_required' }
  if (isBuddhistEraInput(value.date)) return { ok: false, error: 'buddhist_year' }
  const at = zonedLocalToUtc(value.date, value.time, value.timeZone)
  if (!at) return { ok: false, error: 'invalid' }
  if (Date.parse(at) <= now.getTime()) return { ok: false, error: 'in_past' }
  return { ok: true, payload: { mode: 'at', at } }
}

/** RFC 3339 UTC for an expiry entered as a local datetime-local value (YYYY-MM-DDTHH:MM). */
export function localDateTimeInputToUtc(value: string, timeZone: string): string | null {
  if (!value) return null
  const [date = '', time = ''] = value.split('T')
  return zonedLocalToUtc(date, time.slice(0, 5), timeZone)
}

/** datetime-local value (YYYY-MM-DDTHH:MM) of an instant in `timeZone`. */
export function utcToLocalDateTimeInput(value: string | null | undefined, timeZone: string): string {
  if (!value) return ''
  const parts = utcToZonedLocal(value, timeZone)
  return parts ? `${parts.date}T${parts.time}` : ''
}
