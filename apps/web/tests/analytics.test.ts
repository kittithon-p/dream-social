import { describe, expect, it } from 'vitest'

import { analyticsApi, overviewSchema, type AccountDay } from '@/lib/api/analytics'
import { change, lastDays, latestByAccount } from '@/lib/pages/analytics'

describe('analytics helpers', () => {
  it('counts the last 30 days in the viewer zone', () => {
    expect(lastDays(new Date('2026-12-31T20:00:00Z'), 'Asia/Bangkok')).toEqual({ from: '2026-12-03', to: '2027-01-01' })
  })

  it('never turns an unknown value into a change', () => {
    expect(change(150, 100)).toBe(0.5)
    expect(change(null, 100)).toBeNull()
    expect(change(5, null)).toBeNull()
    expect(change(5, 0)).toBeNull()
    expect(change(0, 10)).toBe(-1)
  })

  it('keeps the newest day per account', () => {
    const day = (id: string, date: string) => ({ social_account_id: id, date, account_name: id }) as AccountDay
    expect(latestByAccount([day('a', '2026-12-02'), day('a', '2026-12-01'), day('b', '2026-12-01')]).map((row) => row.date)).toEqual(['2026-12-02', '2026-12-01'])
  })

  it('keeps null metrics as null and builds the export link', () => {
    const summary = { posts: 1, metrics: { views: null, likes: 0 } }
    const parsed = overviewSchema.parse({ from: '2026-12-01', to: '2026-12-02', current: summary, previous: summary, excluded_providers: null })
    expect(parsed.current.metrics).toEqual({ views: null, likes: 0 })
    expect(analyticsApi.exportUrl('w', { from: '2026-12-01', to: '2026-12-02', brand_id: undefined }, 'csv')).toBe('/api/v1/workspaces/w/analytics/export?from=2026-12-01&to=2026-12-02&format=csv')
  })
})
