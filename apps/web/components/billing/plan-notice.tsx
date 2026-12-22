'use client'

import { CircleAlert } from 'lucide-react'

import { useI18n } from '@/components/providers/i18n-provider'
import type { FEATURE_KEYS } from '@/lib/api/plans'

import { usePlan } from './use-plan'

/** Says before anything is filled in that the plan does not include this page's feature. */
export function PlanNotice({ feature }: { feature: (typeof FEATURE_KEYS)[number] }) {
  const { dict, t } = useI18n()
  const plan = usePlan()
  if (plan.data?.features[feature] !== false) return null
  return (
    <p role="status" className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">
      <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
      {t(dict.planPage.featureOff, { name: dict.planPage.featureNames[feature] })}
    </p>
  )
}
