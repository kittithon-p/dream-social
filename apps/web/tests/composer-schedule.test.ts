import { describe, expect, it } from 'vitest'

import {
  buildSchedulePayload,
  defaultScheduleSlot,
  localDateTimeInputToUtc,
  utcToLocalDateTimeInput,
  utcToZonedLocal,
  zonedLocalToUtc,
} from '@/lib/composer/schedule'

const now = new Date('2026-12-21T05:00:00Z') // 12:00 in Bangkok

describe('time zone conversion', () => {
  it('converts Asia/Bangkok wall time to UTC', () => {
    expect(zonedLocalToUtc('2026-12-22', '09:00', 'Asia/Bangkok')).toBe('2026-12-22T02:00:00Z')
    expect(zonedLocalToUtc('2026-12-22', '06:30', 'Asia/Bangkok')).toBe('2026-12-21T23:30:00Z')
  })

  it('handles other zones and DST', () => {
    expect(zonedLocalToUtc('2026-07-01', '09:00', 'America/New_York')).toBe('2026-07-01T13:00:00Z')
    expect(zonedLocalToUtc('2026-12-01', '09:00', 'America/New_York')).toBe('2026-12-01T14:00:00Z')
  })

  it('rejects malformed input', () => {
    expect(zonedLocalToUtc('2026-02-30', '09:00', 'Asia/Bangkok')).toBeNull()
    expect(zonedLocalToUtc('2026-12-22', '25:00', 'Asia/Bangkok')).toBeNull()
    expect(zonedLocalToUtc('22/12/2026', '09:00', 'Asia/Bangkok')).toBeNull()
  })

  it('round-trips UTC to local parts', () => {
    expect(utcToZonedLocal('2026-12-21T23:30:00Z', 'Asia/Bangkok')).toEqual({ date: '2026-12-22', time: '06:30' })
    expect(utcToLocalDateTimeInput('2026-12-22T02:00:00Z', 'Asia/Bangkok')).toBe('2026-12-22T09:00')
    expect(localDateTimeInputToUtc('2026-12-22T09:00', 'Asia/Bangkok')).toBe('2026-12-22T02:00:00Z')
    expect(localDateTimeInputToUtc('', 'Asia/Bangkok')).toBeNull()
  })

  it('suggests the next full hour at least 30 minutes away', () => {
    expect(defaultScheduleSlot(new Date('2026-12-21T05:10:00Z'), 'Asia/Bangkok')).toEqual({ date: '2026-12-21', time: '13:00' })
    expect(defaultScheduleSlot(new Date('2026-12-21T05:40:00Z'), 'Asia/Bangkok')).toEqual({ date: '2026-12-21', time: '14:00' })
  })
})

describe('buildSchedulePayload', () => {
  it('builds mode=at with an RFC 3339 UTC instant', () => {
    expect(buildSchedulePayload({ mode: 'at', date: '2026-12-22', time: '09:00', timeZone: 'Asia/Bangkok' }, now)).toEqual({
      ok: true,
      payload: { mode: 'at', at: '2026-12-22T02:00:00Z' },
    })
  })

  it('builds queue and next_slot without a time', () => {
    expect(buildSchedulePayload({ mode: 'queue', timeZone: 'Asia/Bangkok' }, now)).toEqual({ ok: true, payload: { mode: 'queue' } })
    expect(buildSchedulePayload({ mode: 'next_slot', date: 'x', timeZone: 'Asia/Bangkok' }, now)).toEqual({ ok: true, payload: { mode: 'next_slot' } })
  })

  it('reports missing, invalid and past values', () => {
    expect(buildSchedulePayload({ mode: 'at', time: '09:00', timeZone: 'Asia/Bangkok' }, now)).toEqual({ ok: false, error: 'date_required' })
    expect(buildSchedulePayload({ mode: 'at', date: '2026-12-22', timeZone: 'Asia/Bangkok' }, now)).toEqual({ ok: false, error: 'time_required' })
    expect(buildSchedulePayload({ mode: 'at', date: '2026-13-01', time: '09:00', timeZone: 'Asia/Bangkok' }, now)).toEqual({ ok: false, error: 'invalid' })
    expect(buildSchedulePayload({ mode: 'at', date: '2026-12-21', time: '11:59', timeZone: 'Asia/Bangkok' }, now)).toEqual({ ok: false, error: 'in_past' })
  })
})
