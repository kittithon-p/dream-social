import { Temporal } from 'temporal-polyfill'

import { clampRange } from '@/lib/composer/calendar'

/** The two views the calendar opens with: the month on a wide screen, the week as a list on a narrow one. */
export type CalendarFirstView = 'dayGridMonth' | 'listWeek'

/** The screen width from which the calendar opens as a month. */
export const CALENDAR_WIDE = '(min-width: 768px)'

/** A month is always drawn as six whole weeks. */
const MONTH_DAYS = 42

/**
 * The range the calendar asks for when it opens, before the drawing library has said so: the same days,
 * from midnight to midnight in the viewer's time zone. Both the server and the first drawing ask with it.
 * `firstDay` counts from 0 for Sunday.
 */
export function calendarFirstRange(now: Date, timeZone: string, firstDay: number, view: CalendarFirstView): { from: string; to: string } {
  const today = Temporal.Instant.fromEpochMilliseconds(now.getTime()).toZonedDateTimeISO(timeZone).toPlainDate()
  const anchor = view === 'dayGridMonth' ? today.with({ day: 1 }) : today
  // Temporal counts Monday as 1 and Sunday as 7.
  const start = anchor.subtract({ days: (anchor.dayOfWeek - firstDay + 7) % 7 })
  const end = start.add({ days: view === 'dayGridMonth' ? MONTH_DAYS : 7 })
  const midnight = (day: Temporal.PlainDate) => new Date(day.toZonedDateTime(timeZone).epochMilliseconds)
  return clampRange(midnight(start), midnight(end))
}
