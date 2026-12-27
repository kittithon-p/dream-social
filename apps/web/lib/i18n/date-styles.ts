/**
 * How dates and times are written, everywhere: on pages, inside messages, in the calendar and in date fields. The
 * language decides names and order; a time is always given in 24 hours, so 15:46 reads the same on every page.
 * The server's layouts (i18n/server/<code>.json, `format.*`) say the same; tests/date-formats.test.ts compares them.
 */
export type DateTimeStyle = 'datetime' | 'date' | 'time' | 'long-date' | 'weekday-date' | 'month-year'

export const DATE_TIME_STYLES: Record<DateTimeStyle, Intl.DateTimeFormatOptions> = {
  datetime: { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' },
  date: { day: 'numeric', month: 'short', year: 'numeric' },
  time: { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' },
  'long-date': { day: 'numeric', month: 'long', year: 'numeric' },
  'weekday-date': { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' },
  'month-year': { month: 'long', year: 'numeric' },
}
