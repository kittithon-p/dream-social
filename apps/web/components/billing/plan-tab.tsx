'use client'

import { useMutation } from '@tanstack/react-query'
import { CreditCard } from 'lucide-react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { plansApi } from '@/lib/api/plans'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { useLeft } from '@/lib/hooks/use-left'
import { intlLocale } from '@/lib/i18n'
import { Rich } from '@/lib/i18n/rich'
import { formatBytes, usageShare } from '@/lib/pages/plans'

import { useBilling, usePlan } from './use-plan'

export function PlanTab() {
  const { dict, t, locale } = useI18n()
  const copy = dict.planPage
  const plan = usePlan()
  if (plan.isPending) return <LoadingState rows={4} />
  if (unreadable(plan)) return <ErrorState error={plan.error} onRetry={() => void plan.refetch()} />
  const number = new Intl.NumberFormat(intlLocale(locale), { maximumFractionDigits: 2 })
  const names = copy.limitNames as Record<string, string>
  const amount = (key: string, value: number) => (key === 'storage_bytes' ? formatBytes(value, intlLocale(locale)) : key === 'ai_usd_per_month' ? `US$ ${number.format(value)}` : number.format(value))
  const { limits, features, source, name } = plan.data
  return (
    <div className="max-w-3xl space-y-8">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">{name ? t(copy.current, { name }) : copy.noPlan}</h2>
        <p className="text-sm text-muted-foreground">{(copy.sources as Record<string, string>)[source] ?? ''}</p>
      </div>
      {limits.length === 0 ? (
        <p className="text-sm">{copy.unlimited}</p>
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {limits.map((entry) => {
            const full = entry.used >= entry.limit
            return (
              <li key={entry.key} className="space-y-1.5 px-4 py-3 text-sm">
                <div className="flex flex-wrap justify-between gap-2">
                  <span className="font-medium">{names[entry.key] ?? entry.key}</span>
                  <span className={full ? 'tabular text-destructive' : 'tabular text-muted-foreground'}>
                    {t(copy.usedOf, { used: amount(entry.key, entry.used), limit: amount(entry.key, entry.limit) })}
                  </span>
                </div>
                <div role="meter" aria-label={names[entry.key] ?? entry.key} aria-valuemin={0} aria-valuemax={entry.limit} aria-valuenow={Math.min(entry.used, entry.limit)} className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                  <div className={full ? 'h-full bg-destructive' : 'h-full bg-primary'} style={{ width: `${usageShare(entry.used, entry.limit) * 100}%` }} />
                </div>
                {full ? <p className="text-xs text-destructive">{copy.full}</p> : null}
              </li>
            )
          })}
        </ul>
      )}
      {Object.values(features).some((on) => !on) ? (
        <div className="space-y-2 text-sm">
          <h3 className="font-semibold">{copy.notIncluded}</h3>
          <ul className="list-disc ps-5 text-muted-foreground">
            {Object.entries(features)
              .filter(([, on]) => !on)
              .map(([key]) => (
                <li key={key}>{(copy.featureNames as Record<string, string>)[key] ?? key}</li>
              ))}
          </ul>
        </div>
      ) : null}
      <Billing />
    </div>
  )
}

function Billing() {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const copy = dict.planPage
  const plan = usePlan()
  const billing = useBilling(plan.data?.enabled ?? false)
  const left = useLeft()
  const open = useMutation({
    mutationFn: (code: string | null) => (code ? plansApi.checkout(workspaceId, code) : plansApi.portal(workspaceId)),
    // The payment provider's own page, unless the person went elsewhere meanwhile.
    onSuccess: ({ url }) => {
      if (!left.current) window.location.assign(url)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  // No billing on this installation (404), or the person may not pay.
  if (!billing.data) return null
  const { status, grace_until, portal_available, subscribed, offers } = billing.data
  return (
    <section aria-labelledby="billing" className="space-y-3">
      <h3 id="billing" className="font-semibold">
        {copy.billing}
      </h3>
      {status && !(status === 'past_due' && grace_until) ? <p className="text-sm">{(copy.statuses as Record<string, string>)[status] ?? status}</p> : null}
      {status === 'past_due' && grace_until ? (
        <p className="text-sm text-warning-subtle-foreground">
          <Rich template={copy.banner.pastDueUntil} values={{ date: <Time value={grace_until} /> }} />
        </p>
      ) : null}
      <div className="flex flex-wrap gap-2">
        {!subscribed
          ? offers.map((offer) => (
              <Button key={offer.code} type="button" size="sm" disabled={open.isPending} onClick={() => open.mutate(offer.code)}>
                <CreditCard aria-hidden />
                {t(copy.subscribe, { name: offer.name })}
              </Button>
            ))
          : null}
        {portal_available ? (
          <Button type="button" size="sm" variant="outline" disabled={open.isPending} onClick={() => open.mutate(null)}>
            {copy.manage}
          </Button>
        ) : null}
      </div>
    </section>
  )
}
