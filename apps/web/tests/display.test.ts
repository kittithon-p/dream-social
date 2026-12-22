import { describe, expect, it } from 'vitest'

import type { CalendarItem } from '@/lib/api/content-schemas'
import { toCalendarEvents } from '@/lib/composer/calendar'
import { buildSchedulePayload } from '@/lib/composer/schedule'
import { formatDateTime, formatPlainDate, isBuddhistEraInput } from '@/lib/datetime'
import { createCampaignSchema } from '@/lib/forms/content-schemas'
import { enDict, thDict } from './dicts'
import { actionLabel, targetName } from '@/lib/pages/audit'
import { ambiguousBrandNames, brandShortName, brandsUsingColor } from '@/lib/pages/brands'

describe('displayed years', () => {
  const instant = '2026-12-31T18:00:00Z' // already 2027 in Bangkok

  it('uses the Buddhist year in Thai and the Gregorian year in English', () => {
    for (const style of ['datetime', 'date', 'long-date', 'weekday-date', 'month-year'] as const) {
      expect(formatDateTime(instant, { locale: 'th', timeZone: 'Asia/Bangkok', style })).toContain('2570')
      expect(formatDateTime(instant, { locale: 'en', timeZone: 'Asia/Bangkok', style })).toContain('2027')
    }
  })

  it('formats date-only values without shifting the day', () => {
    expect(formatPlainDate('2026-12-31', 'th')).toContain('31')
    expect(formatPlainDate('2026-12-31', 'th')).toContain('2569')
    expect(formatPlainDate('2026-12-31', 'en')).toContain('2026')
    expect(formatPlainDate('unknown', 'th')).toBe('unknown')
  })

  it('rejects a Buddhist year typed into a date input and keeps API values Gregorian', () => {
    expect(isBuddhistEraInput('2569-12-22')).toBe(true)
    expect(isBuddhistEraInput('2026-12-22T09:00')).toBe(false)
    const value = { mode: 'at', date: '2569-12-23', time: '09:00', timeZone: 'Asia/Bangkok' } as const
    expect(buildSchedulePayload(value)).toEqual({ ok: false, error: 'buddhist_year' })
    const ok = buildSchedulePayload({ ...value, date: '2026-12-23' }, new Date('2026-12-22T00:00:00Z'))
    expect(ok).toEqual({ ok: true, payload: { mode: 'at', at: '2026-12-23T02:00:00Z' } })
    const campaign = createCampaignSchema(thDict).safeParse({ brand_id: 'b', name: 'n', description: '', color: '#354FCC', status: 'active', starts_on: '2569-01-01', ends_on: '', utm_campaign: '' })
    expect(campaign.success).toBe(false)
  })
})

describe('activity labels', () => {
  it('labels known codes and leaves unknown ones to the caller', () => {
    expect(actionLabel('post.schedule', thDict.audit)).toBe('ตั้งเวลาโพสต์')
    expect(actionLabel('brand.delete', enDict.audit)).toBe('Deleted a brand')
    expect(actionLabel('mcp.create_post', enDict.audit)).toBe('AI assistant used the tool create_post')
    expect(actionLabel('mcp.create_post.dry_run', enDict.audit)).toContain('without changing anything')
    expect(actionLabel('something.new', enDict.audit)).toBeNull()
    expect(actionLabel('toString', enDict.audit)).toBeNull()
    expect(targetName({ title: 'Post A' })).toBe('Post A')
    expect(targetName({ count: 2 })).toBeNull()
  })
})

describe('brands sharing a colour', () => {
  const brands = [
    { id: 'd', name: 'Blue Harbor', color: '#354FCC' },
    { id: 'b', name: 'Shop4You', color: '#354fcc' },
    { id: 'o', name: 'Other', color: '#AA0000' },
  ]

  it('derives short names only for the colliding brands', () => {
    expect(brandShortName('Blue Harbor')).toBe('BH')
    expect(brandShortName('Shop4You')).toBe('S4Y')
    expect(brandShortName('แบรนด์')).toBe('แบร')
    expect([...ambiguousBrandNames(brands)]).toEqual([['d', 'BH'], ['b', 'S4Y']])
    expect(brandsUsingColor(brands, '#354FCC', 'd').map((brand) => brand.id)).toEqual(['b'])
  })

  it('puts the short name on calendar events', () => {
    const item = { target_id: 't', brand_id: 'd', account_name: 'Page', title: 'Hello', caption_excerpt: '', at: '2026-12-22T02:00:00Z', status: 'SCHEDULED', provider: 'mock' } as CalendarItem
    const [event] = toCalendarEvents([item], brands, { canReschedule: false, untitled: '-', shortNames: ambiguousBrandNames(brands) })
    expect(event?.title).toBe('[BH] Page · Hello')
  })
})
