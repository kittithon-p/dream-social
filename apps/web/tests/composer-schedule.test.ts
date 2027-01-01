import { describe, expect, it } from 'vitest'

import {
  buildSchedulePayload,
  defaultScheduleSlot,
  localDateTimeInputToUtc,
  utcToLocalDateTimeInput,
  utcToZonedLocal,
  zonedLocalToUtc,
} from '@/lib/composer/schedule'
import type { Post } from '@/lib/api/content-schemas'
import { canSchedule, EDITABLE_STATUSES, releaseNotice, RESET_ON_EDIT_STATUSES, scheduleWaitsFor, sentBySaving } from '@/components/posts/post-labels'

const now = new Date('2026-12-21T05:00:00Z') // 12:00 in Bangkok
// What is unsaved in the composer: nothing, only the name of the post, or what goes out.
const clean = { dirty: false, edited: false }
const renamed = { dirty: true, edited: false }
const changed = { dirty: true, edited: true }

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

  it('suggests a full hour of the clock people read, also where the zone is off by 30 or 45 minutes', () => {
    // 08:40 in Kolkata and 08:55 in Kathmandu.
    expect(defaultScheduleSlot(new Date('2026-12-21T03:10:00Z'), 'Asia/Kolkata')).toEqual({ date: '2026-12-21', time: '10:00' })
    expect(defaultScheduleSlot(new Date('2026-12-21T03:10:00Z'), 'Asia/Kathmandu')).toEqual({ date: '2026-12-21', time: '10:00' })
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

describe('what scheduling waits for', () => {
  const post = (status: string, approved = false) => ({ status: status as Post['status'], current_version_id: 'v1', approved_version_id: approved ? 'v1' : null })

  it('gives a reason for every status in which the buttons are grey', () => {
    expect(scheduleWaitsFor(null, clean)).toBe('submit')
    expect(Object.fromEntries(Array.from(EDITABLE_STATUSES, (status) => [status, scheduleWaitsFor(post(status), clean)]))).toEqual({
      DRAFT: 'submit', REJECTED: 'submit', FAILED: 'submit', CANCELLED: 'submit', EXPIRED: 'submit',
      PENDING_REVIEW: 'approval', APPROVED: 'approval', SCHEDULED: 'approval', PAUSED: 'approval', QUEUED: 'queued',
    })
    expect(scheduleWaitsFor(post('APPROVED', true), clean)).toBeNull()
    expect(scheduleWaitsFor(post('QUEUED', true), clean)).toBe('queued')
  })

  it('waits for nothing when the person may publish, except for a post that is already on its way', () => {
    expect(scheduleWaitsFor(null, clean, true)).toBeNull()
    expect(scheduleWaitsFor(null, changed, true)).toBeNull()
    for (const status of EDITABLE_STATUSES) {
      expect(scheduleWaitsFor(post(status), changed, true)).toBeNull()
      // A new name alone does not take a post out of the queue.
      for (const unsaved of [clean, renamed]) expect(scheduleWaitsFor(post(status), unsaved, true)).toBe(status === 'QUEUED' ? 'queued' : null)
    }
  })

  it('offers a post nobody approved only to somebody who may publish', () => {
    for (const status of ['DRAFT', 'PENDING_REVIEW', 'REJECTED', 'FAILED', 'CANCELLED', 'EXPIRED']) {
      expect(canSchedule(post(status), true)).toBe(true)
      expect(canSchedule(post(status))).toBe(false)
    }
    expect(canSchedule(post('APPROVED', true))).toBe(true)
    for (const status of ['QUEUED', 'PROCESSING', 'PUBLISHED', 'PARTIALLY_PUBLISHED', 'UNKNOWN']) expect(canSchedule(post(status, true), true)).toBe(false)
  })

  it('says whose decision is overridden', () => {
    const copy = { releaseWaiting: 'waiting', releaseRejected: 'rejected' }
    expect(['PENDING_REVIEW', 'REJECTED', 'DRAFT'].map((status) => releaseNotice(post(status), copy))).toEqual(['waiting', 'rejected', null])
    expect(releaseNotice(null, copy)).toBeNull()
  })

  it('knows when saving has already sent the post, so that it is not sent twice', () => {
    for (const status of RESET_ON_EDIT_STATUSES) expect(sentBySaving(post(status))).toBe(true)
    // Not valid enough to be sent by itself: the server leaves it a draft and sending it shows what is missing.
    expect(sentBySaving(post('DRAFT'))).toBe(false)
    expect(sentBySaving(post('REJECTED'))).toBe(false)
  })

  it('asks to save where saving sends the change for approval by itself, else to submit', () => {
    for (const status of ['PENDING_REVIEW', 'APPROVED', 'SCHEDULED', 'QUEUED', 'PAUSED']) expect(scheduleWaitsFor(post(status, true), changed)).toBe('save')
    expect(scheduleWaitsFor(post('QUEUED', true), renamed)).toBe('queued')
    for (const status of ['DRAFT', 'REJECTED', 'FAILED', 'CANCELLED', 'EXPIRED']) expect(scheduleWaitsFor(post(status, true), changed)).toBe('submit')
  })
})
