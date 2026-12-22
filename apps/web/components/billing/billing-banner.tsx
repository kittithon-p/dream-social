'use client'

import { CircleAlert } from 'lucide-react'
import Link from 'next/link'

import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Rich } from '@/lib/i18n/rich'
import { billingNotice } from '@/lib/pages/plans'

import { useBilling, usePlan } from './use-plan'

/** Tells whoever pays that a payment failed or a subscription ended. Nothing at all when plans are off. */
export function BillingBanner() {
  const { dict } = useI18n()
  const plan = usePlan()
  const billing = useBilling(plan.data?.enabled ?? false)
  const notice = billingNotice(plan.data, billing.data)
  // Someone who cannot pay cannot do anything about it.
  if (!notice || billing.data === undefined) return null
  const copy = dict.planPage.banner
  return (
    <div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-warning/30 bg-warning-subtle px-4 py-2 text-sm text-warning-subtle-foreground sm:px-6 lg:px-8">
      <CircleAlert className="size-4 shrink-0" aria-hidden />
      <p className="min-w-0 flex-1 basis-60">
        {notice === 'lapsed' ? copy.lapsed : billing.data.grace_until ? <Rich template={copy.pastDueUntil} values={{ date: <Time value={billing.data.grace_until} /> }} /> : copy.pastDue}
      </p>
      <Link href="/settings?tab=plan" className="font-medium underline underline-offset-2">
        {copy.action}
      </Link>
    </div>
  )
}
