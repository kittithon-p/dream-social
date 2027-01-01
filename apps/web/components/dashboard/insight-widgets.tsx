'use client'

import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'

import { useApp } from '@/components/app/app-context'
import { useNumbers } from '@/components/analytics/shared'
import { Kept } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Skeleton } from '@/components/ui/skeleton'
import { analyticsApi } from '@/lib/api/analytics'
import { keepInWorkspace } from '@/lib/api/content-hooks'
import { lastDays } from '@/lib/pages/analytics'

/** Engagement and platform API cost of the last 30 days; unknown stays unknown rather than becoming 0. */
export function InsightWidgets() {
  const { dict } = useI18n()
  const copy = dict.dashboardWidgets
  const numbers = useNumbers()
  const { user, workspaceId, selectedBrand, can } = useApp()
  const enabled = can('analytics.read')
  const filter = { ...lastDays(new Date(), user.timezone), brand_id: selectedBrand?.id }
  const overview = useQuery({ queryKey: ['workspaces', workspaceId, 'analytics', 'overview', filter], queryFn: () => analyticsApi.overview(workspaceId, filter), enabled, placeholderData: keepInWorkspace(workspaceId) })
  const usage = useQuery({ queryKey: ['workspaces', workspaceId, 'analytics', 'usage', filter], queryFn: () => analyticsApi.usage(workspaceId, filter), enabled, placeholderData: keepInWorkspace(workspaceId) })
  if (!enabled) return null
  const engagements = overview.data?.current.metrics.engagements ?? null
  const costs = (usage.data?.lines ?? []).map((line) => line.cost_usd).filter((cost) => cost !== null)
  const widgets = [
    { title: dict.dashboard.widgets.engagement, pending: overview.isPending, stale: overview.isPlaceholderData, value: engagements === null ? null : numbers.count(engagements), caption: copy.engagementCaption },
    { title: dict.dashboard.widgets.apiCost, pending: usage.isPending, stale: usage.isPlaceholderData, value: costs.length === 0 ? null : numbers.usd(costs.reduce((sum, cost) => sum + cost, 0)), caption: copy.costCaption },
  ]
  return (
    <>
      {widgets.map((widget) => (
        <article key={widget.title} className="flex min-h-36 flex-col justify-between gap-3 rounded-lg border border-border bg-card p-5">
          <h3 className="font-medium">{widget.title}</h3>
          {widget.pending ? (
            <Skeleton className="h-9 w-24" />
          ) : widget.value === null ? (
            <p className="text-sm text-muted-foreground">{copy.noFigures}</p>
          ) : (
            <Kept busy={widget.stale}>
              <p className="tabular text-3xl font-semibold tracking-tight">{widget.value}</p>
              <p className="text-xs text-muted-foreground">{widget.caption}</p>
            </Kept>
          )}
          <Link href="/analytics" className="text-sm font-medium text-primary underline-offset-4 hover:underline">
            {copy.openReport}
          </Link>
        </article>
      ))}
    </>
  )
}
