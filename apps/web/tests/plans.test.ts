import { describe, expect, it } from 'vitest'

import type { BillingStatus, PlanOverview } from '@/lib/api/plans'
import { billingNotice, formatBytes, usageShare } from '@/lib/pages/plans'

const plan = (patch: Partial<PlanOverview>): PlanOverview => ({ enabled: true, code: 'free', name: 'Free', source: 'default', limits: [], features: {}, month: '', ...patch })
const billing = (status: string): BillingStatus => ({ plan_code: null, status, grace_until: null, subscribed: false, portal_available: false, offers: [] })

describe('billingNotice', () => {
  it('says nothing while plans are off or all is well', () => {
    expect(billingNotice(undefined, billing('past_due'))).toBeNull()
    expect(billingNotice(plan({ enabled: false }), billing('past_due'))).toBeNull()
    expect(billingNotice(plan({ source: 'subscription' }), billing('active'))).toBeNull()
  })
  it('warns about a failed payment and a lapsed subscription', () => {
    expect(billingNotice(plan({ source: 'subscription' }), billing('past_due'))).toBe('past_due')
    expect(billingNotice(plan({ source: 'lapsed' }), billing('canceled'))).toBe('lapsed')
  })
})

describe('usage', () => {
  it('keeps the share between 0 and 1', () => {
    expect(usageShare(5, 10)).toBe(0.5)
    expect(usageShare(20, 10)).toBe(1)
    expect(usageShare(0, 0)).toBe(1)
  })
  it('writes sizes in readable units', () => {
    expect(formatBytes(1536, 'en')).toMatch(/1\.5/)
    expect(formatBytes(1024 ** 3, 'en')).toMatch(/^1\s?GB$/)
  })
})
