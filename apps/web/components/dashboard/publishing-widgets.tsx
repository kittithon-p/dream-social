'use client'

import type { UseQueryResult } from '@tanstack/react-query'
import Link from 'next/link'
import { useAnswered } from '@/lib/hooks/use-answered'
import { useState } from 'react'

import { useApp, useViewerTimeZone } from '@/components/app/app-context'
import { ErrorState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { Kept } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Skeleton } from '@/components/ui/skeleton'
import { useCalendar, usePendingApprovals, usePosts, useQueue, useSocialAccounts } from '@/lib/api/content-hooks'
import { unreadable } from '@/lib/api/query-state'
import { byTokenExpiry, dayOfMonth, liveItems, monthRange, nextScheduled, unhealthyAccounts } from '@/lib/pages/dashboard'

function Widget({ title, href, children }: { title: string; href: string; children: React.ReactNode }) {
  const { dict } = useI18n()
  return (
    <article className="flex min-h-36 flex-col justify-between gap-4 rounded-lg border border-border bg-card p-5">
      <div className="flex items-start justify-between gap-3">
        <h3 className="font-medium">{title}</h3>
        <Link href={href} aria-label={`${dict.dashboardWidgets.viewAll}: ${title}`} className="shrink-0 text-xs text-primary hover:underline">
          {dict.dashboardWidgets.viewAll}
        </Link>
      </div>
      <div className="space-y-1">{children}</div>
    </article>
  )
}

function Body({ allowed = true, query, children }: { allowed?: boolean; query: UseQueryResult<unknown>; children: () => React.ReactNode }) {
  const { dict } = useI18n()
  if (!allowed) return <p className="text-sm text-muted-foreground">{dict.dashboardWidgets.noPermission}</p>
  if (query.isPending)
    return (
      <div role="status" aria-busy="true">
        <span className="sr-only">{dict.common.loading}</span>
        <Skeleton className="h-8 w-24" />
      </div>
    )
  if (unreadable(query)) return <ErrorState compact error={query.error} onRetry={() => void query.refetch()} />
  return <Kept busy={query.isPlaceholderData} className="space-y-1">{children()}</Kept>
}

const Big = ({ children }: { children: React.ReactNode }) => <p className="tabular text-2xl font-semibold">{children}</p>
const Note = ({ children }: { children: React.ReactNode }) => <p className="text-sm text-muted-foreground">{children}</p>

export function PublishingWidgets() {
  const { dict, t } = useI18n()
  const { workspaceId, selectedBrand, can } = useApp()
  const timeZone = useViewerTimeZone()
  const brandId = selectedBrand?.id
  const readPosts = can('posts.read')
  const readAccounts = can('social_accounts.read')
  const [now] = useState(() => new Date())
  const month = useCalendar(workspaceId, readPosts ? { ...monthRange(now, timeZone), brand_id: brandId, timezone: timeZone } : null)
  const approvals = usePendingApprovals(workspaceId, readPosts)
  const queue = useQueue(workspaceId, brandId, readPosts, { keep: true })
  const failed = usePosts(workspaceId, { brand_id: brandId, status: 'FAILED,UNKNOWN' }, readPosts, { keep: true })
  const failedMore = useAnswered(failed.hasNextPage, failed.isPlaceholderData)
  const accounts = useSocialAccounts(workspaceId, brandId, readAccounts, { keep: true })
  const copy = dict.dashboardWidgets
  const titles = dict.dashboard.widgets

  return (
    <>
      <Widget title={titles.todayPosts} href="/calendar">
        <Body allowed={readPosts} query={month}>
          {() => {
            const today = dayOfMonth(now.toISOString(), timeZone)
            const items = liveItems(month.data ?? []).filter((item) => dayOfMonth(item.at, timeZone) === today)
            return (
              <>
                <Big>{t(copy.todayCount, { count: items.length })}</Big>
                <Note>{t(copy.todayPublished, { count: items.filter((item) => item.status === 'PUBLISHED').length })}</Note>
              </>
            )
          }}
        </Body>
      </Widget>
      <Widget title={titles.pendingApproval} href="/approvals">
        <Body allowed={readPosts} query={approvals}>
          {() => <Big>{t(copy.pendingCount, { count: (approvals.data ?? []).filter((request) => !brandId || request.brand_id === brandId).length })}</Big>}
        </Body>
      </Widget>
      <Widget title={titles.scheduled} href="/queue">
        <Body allowed={readPosts} query={queue}>
          {() => <Big>{t(queue.data?.has_more ? copy.scheduledCountMore : copy.scheduledCount, { count: queue.data?.items.length ?? 0 })}</Big>}
        </Body>
      </Widget>
      <Widget title={titles.failed} href="/failed">
        <Body allowed={readPosts} query={failed}>
          {() => {
            const count = failed.data?.pages.reduce((sum, page) => sum + page.data.length, 0) ?? 0
            return <Big>{t(failedMore ? copy.failedCountMore : copy.failedCount, { count })}</Big>
          }}
        </Body>
      </Widget>
      <Widget title={titles.nextPost} href="/queue">
        <Body allowed={readPosts} query={queue}>
          {() => {
            const next = nextScheduled(queue.data?.items ?? [], now)
            return next ? (
              <>
                <Big>
                  <Time value={next.scheduled_at} />
                </Big>
                <Note>{`${next.account_name} · ${next.title || dict.postList.untitled}`}</Note>
              </>
            ) : (
              <Note>{copy.nextPostNone}</Note>
            )
          }}
        </Body>
      </Widget>
      <Widget title={titles.socialHealth} href="/social-accounts">
        <Body allowed={readAccounts} query={accounts}>
          {() => {
            const all = accounts.data ?? []
            const issues = unhealthyAccounts(all)
            const live = all.filter((account) => account.publish_mode === 'live').length
            return (
              <>
                <Big>{all.length === 0 ? copy.noAccounts : issues.length === 0 ? t(copy.healthAll, { count: all.length }) : t(copy.healthIssues, { count: issues.length })}</Big>
                {live > 0 ? <Note>{t(copy.liveWarning, { count: live })}</Note> : null}
              </>
            )
          }}
        </Body>
      </Widget>
      <Widget title={titles.tokenExpiration} href="/social-accounts">
        <Body allowed={readAccounts} query={accounts}>
          {() => {
            const expiring = byTokenExpiry(accounts.data ?? []).slice(0, 3)
            if (expiring.length === 0) return <Note>{copy.noExpiry}</Note>
            return (
              <ul className="space-y-1 text-sm">
                {expiring.map(({ account, expiresAt }) => (
                  <li key={account.id} className="flex justify-between gap-3">
                    <span dir="auto" className="truncate">{account.display_name}</span>
                    <Time value={expiresAt} style="date" />
                  </li>
                ))}
              </ul>
            )
          }}
        </Body>
      </Widget>
    </>
  )
}
