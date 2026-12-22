import { describe, expect, it } from 'vitest'

import { calendarItemSchema, postVersionSchema, type CalendarItem } from '@/lib/api/content-schemas'
import { clampRange, contrastText, EMPTY_FILTERS, facetValues, matchesFilters, toCalendarEvents } from '@/lib/composer/calendar'
import { changedFields, diffText, previousVersion } from '@/lib/composer/diff'
import { contentIssues, isEngineUnavailable, ruleViolations } from '@/lib/composer/errors'
import { ApiError } from '@/lib/api/client'

const item = (over: Partial<CalendarItem> = {}): CalendarItem =>
  calendarItemSchema.parse({
    target_id: 't1',
    post_id: 'p1',
    brand_id: 'b1',
    campaign_id: null,
    social_account_id: 'a1',
    account_name: 'Blue Harbor FB',
    provider: 'facebook',
    content_format: 'feed',
    content_kind: 'feed',
    status: 'SCHEDULED',
    title: 'เปิดร้านใหม่',
    caption_excerpt: 'สรุปกำหนดการ',
    at: '2026-12-22T02:00:00Z',
    scheduled_at: '2026-12-22T02:00:00Z',
    published_at: null,
    external_url: null,
    ...over,
  })

const brands = [
  { id: 'b1', color: '#354FCC', name: 'Blue Harbor' },
  { id: 'b2', color: '#FFE066', name: 'Shop4You' },
]

describe('calendar mapping', () => {
  it('maps items to events coloured by brand with editable scheduled targets', () => {
    const [event] = toCalendarEvents([item()], brands, { canReschedule: true, untitled: '(untitled)' })
    expect(event).toMatchObject({
      id: 't1',
      start: '2026-12-22T02:00:00Z',
      title: 'Blue Harbor FB · เปิดร้านใหม่',
      color: '#354FCC',
      contrastColor: '#FFFFFF',
      editable: true,
      className: 'ds-event ds-status-scheduled',
    })
    expect(event?.extendedProps.brandName).toBe('Blue Harbor')
  })

  it('locks published items and users without posts.schedule', () => {
    expect(toCalendarEvents([item({ status: 'PUBLISHED' })], brands, { canReschedule: true, untitled: '' })[0]?.editable).toBe(false)
    expect(toCalendarEvents([item()], brands, { canReschedule: false, untitled: '' })[0]?.editable).toBe(false)
  })

  it('uses dark text on light brand colours and a fallback colour', () => {
    expect(contrastText('#FFE066')).toBe('#1B2138')
    const [event] = toCalendarEvents([item({ brand_id: 'missing', title: '', caption_excerpt: 'บรรทัดแรก\nบรรทัดสอง' })], brands, {
      canReschedule: true,
      untitled: '(untitled)',
    })
    expect(event?.color).toBe('#354FCC')
    expect(event?.title).toBe('Blue Harbor FB · บรรทัดแรก')
  })

  it('filters by platform, status, campaign and search text', () => {
    const items = [item(), item({ target_id: 't2', provider: 'x', status: 'PUBLISHED', campaign_id: 'c1', title: 'Summer' })]
    expect(items.filter((i) => matchesFilters(i, { ...EMPTY_FILTERS, providers: ['x'] })).map((i) => i.target_id)).toEqual(['t2'])
    expect(items.filter((i) => matchesFilters(i, { ...EMPTY_FILTERS, statuses: ['SCHEDULED'] })).map((i) => i.target_id)).toEqual(['t1'])
    expect(items.filter((i) => matchesFilters(i, { ...EMPTY_FILTERS, campaignId: 'c1' })).map((i) => i.target_id)).toEqual(['t2'])
    expect(items.filter((i) => matchesFilters(i, { ...EMPTY_FILTERS, search: 'summ' })).map((i) => i.target_id)).toEqual(['t2'])
    expect(facetValues(items)).toEqual({ providers: ['facebook', 'x'], statuses: ['PUBLISHED', 'SCHEDULED'] })
  })

  it('clamps the query range to 100 days', () => {
    const range = clampRange(new Date('2026-01-01T00:00:00Z'), new Date('2026-12-31T00:00:00Z'))
    expect(range).toEqual({ from: '2026-01-01T00:00:00.000Z', to: '2026-04-11T00:00:00.000Z' })
  })
})

const version = (over: Record<string, unknown>) =>
  postVersionSchema.parse({ id: 'v', version_no: 1, caption: '', created_at: '2026-12-21T00:00:00Z', ...over })

describe('approval diff', () => {
  it('diffs by words', () => {
    expect(diffText('สมัคร รอบ 3 วันนี้', 'สมัคร รอบ 4 วันนี้')).toEqual([
      { type: 'same', text: 'สมัคร รอบ ' },
      { type: 'removed', text: '3' },
      { type: 'added', text: '4' },
      { type: 'same', text: ' วันนี้' },
    ])
    expect(diffText('', 'new')).toEqual([{ type: 'added', text: 'new' }])
    expect(diffText('same', 'same')).toEqual([{ type: 'same', text: 'same' }])
  })

  it('lists changed fields and finds the previous version', () => {
    const v1 = version({ id: 'v1', version_no: 1, caption: 'a', hashtags: ['x'] })
    const v2 = version({ id: 'v2', version_no: 2, caption: 'b', hashtags: ['x'], link_url: 'https://a.co' })
    expect(changedFields(v1, v2)).toEqual(['caption', 'link_url'])
    expect(changedFields(null, v2)).toEqual([])
    expect(previousVersion([v2, v1], 'v2')?.id).toBe('v1')
    expect(previousVersion([v2, v1], 'v1')).toBeNull()
  })
})

describe('content API errors', () => {
  it('groups rule violations per target with their params', () => {
    const violations = [
      { target_id: 't1', account: 'Page', code: 'min_interval', params: { minutes: 120 } },
      { target_id: 't1', code: 'daily_limit', params: { limit: 2, date: '2026-12-22' } },
    ]
    const error = new ApiError({ code: 'schedule_rule_violation', status: 422, message: 'x', params: { violations } })
    expect(ruleViolations(error)).toEqual([{ targetId: 't1', account: 'Page', items: [{ code: 'min_interval', params: { minutes: 120 } }, { code: 'daily_limit', params: { limit: 2, date: '2026-12-22' } }] }])
  })

  it('parses content_invalid issues', () => {
    const issues = [{ social_account_id: 'a1', code: 'caption_too_long', params: { count: 3, limit: 2 } }, { code: 'no_targets' }]
    const error = new ApiError({ code: 'content_invalid', status: 422, message: 'x', params: { issues } })
    expect(contentIssues(error)).toEqual([
      { accountId: 'a1', code: 'caption_too_long', params: { count: 3, limit: 2 } },
      { accountId: '', code: 'no_targets' },
    ])
  })

  it('detects the 503 engine_unavailable state', () => {
    expect(isEngineUnavailable(new ApiError({ code: 'engine_unavailable', status: 503, message: 'x' }))).toBe(true)
    expect(isEngineUnavailable(new ApiError({ code: 'internal_error', status: 503, message: 'x' }))).toBe(false)
  })
})
