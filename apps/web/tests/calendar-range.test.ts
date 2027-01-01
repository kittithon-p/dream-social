import { describe, expect, it } from 'vitest'

import registry from '@/i18n/registry.json'
import { CALENDAR_NOT_DRAWN_ON_SERVER, calendarFirstRange } from '@/lib/pages/calendar-range'

// 2027-01-01 18:30 UTC is already Saturday 2 January in Bangkok, still Friday 1 January in New York.
const now = new Date('2027-01-01T18:30:00.000Z')

describe('calendarFirstRange', () => {
  it('asks for six whole weeks around the month, in the viewer\'s time zone', () => {
    expect(calendarFirstRange(now, 'Asia/Bangkok', 1, 'dayGridMonth')).toEqual({ from: '2026-12-27T17:00:00.000Z', to: '2027-02-07T17:00:00.000Z' })
    expect(calendarFirstRange(now, 'America/New_York', 0, 'dayGridMonth')).toEqual({ from: '2026-12-27T05:00:00.000Z', to: '2027-02-07T05:00:00.000Z' })
    expect(calendarFirstRange(now, 'UTC', 6, 'dayGridMonth')).toEqual({ from: '2026-12-26T00:00:00.000Z', to: '2027-02-06T00:00:00.000Z' })
  })

  it('takes the month of the day that it is where the viewer is', () => {
    const edge = new Date('2027-01-31T20:00:00.000Z')
    expect(calendarFirstRange(edge, 'Asia/Bangkok', 1, 'dayGridMonth').from).toBe('2027-01-31T17:00:00.000Z')
    expect(calendarFirstRange(edge, 'UTC', 1, 'dayGridMonth').from).toBe('2026-12-28T00:00:00.000Z')
  })

  it('asks for the week of today for the list, from each first weekday', () => {
    expect(calendarFirstRange(now, 'Asia/Bangkok', 1, 'listWeek')).toEqual({ from: '2026-12-27T17:00:00.000Z', to: '2027-01-03T17:00:00.000Z' })
    expect(calendarFirstRange(now, 'Asia/Bangkok', 0, 'listWeek')).toEqual({ from: '2026-12-26T17:00:00.000Z', to: '2027-01-02T17:00:00.000Z' })
    // Saturday is the first day of this week already.
    expect(calendarFirstRange(now, 'Asia/Bangkok', 6, 'listWeek')).toEqual({ from: '2027-01-01T17:00:00.000Z', to: '2027-01-08T17:00:00.000Z' })
  })

  it('keeps midnight across a change of the clocks', () => {
    const march = new Date('2027-03-15T12:00:00.000Z')
    expect(calendarFirstRange(march, 'America/New_York', 0, 'dayGridMonth')).toEqual({ from: '2027-02-28T05:00:00.000Z', to: '2027-04-11T04:00:00.000Z' })
  })
})

describe('CALENDAR_NOT_DRAWN_ON_SERVER', () => {
  // A narrow or thin space in a date is where the server's and a browser's language data differ. Arabic and
  // Vietnamese are there for WebKit's wording, which no test on this server can see.
  it('names the languages whose full date this server writes with a narrow space, and the two WebKit words differently', () => {
    const narrow = registry.filter((language) => {
      const parts = new Intl.DateTimeFormat(language.intl, { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' }).formatToParts(new Date(Date.UTC(2026, 11, 28)))
      return parts.some((part) => /[\u2009\u202f]/.test(part.value))
    })
    expect([...narrow.map((language) => language.code), 'ar', 'vi'].sort()).toEqual([...CALENDAR_NOT_DRAWN_ON_SERVER].sort())
  })
})
