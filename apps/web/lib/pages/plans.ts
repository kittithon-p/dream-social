import type { BillingStatus, PlanOverview } from '@/lib/api/plans'

/** Share of a limit in use, 0 to 1. A limit of 0 is full as soon as it is looked at. */
export function usageShare(used: number, limit: number): number {
  if (limit <= 0) return 1
  return Math.min(1, Math.max(0, used / limit))
}

/** A readable size in the units people know from their own computer (1024-based). */
export function formatBytes(bytes: number, locale: string): string {
  const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'] as const
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return new Intl.NumberFormat(locale, { style: 'unit', unit: units[unit], unitDisplay: 'short', maximumFractionDigits: 1 }).format(value)
}

export type BillingNotice = 'past_due' | 'lapsed' | null

/** What a person who pays should be told at the top of every page, if anything. */
export function billingNotice(plan: PlanOverview | undefined, billing: BillingStatus | undefined): BillingNotice {
  if (!plan?.enabled) return null
  if (billing?.status === 'past_due') return 'past_due'
  if (plan.source === 'lapsed') return 'lapsed'
  return null
}
