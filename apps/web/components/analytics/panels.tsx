'use client'

import { queryOptions, useQuery, type QueryClient, type UseQueryResult } from '@tanstack/react-query'
import { ChartColumn as ChartColumnIcon, ExternalLink, Gauge as GaugeIcon } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { Kept } from '@/components/common/waiting'
import { ProviderMark } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { keepInWorkspace } from '@/lib/api/content-hooks'
import { analyticsApi, METRICS, type AnalyticsFilter, type Metric, type TimeSlot } from '@/lib/api/analytics'
import { unreadable } from '@/lib/api/query-state'
import { useAnswered } from '@/lib/hooks/use-answered'
import { formatClock, formatPlainDate } from '@/lib/datetime'
import { intlLocale } from '@/lib/i18n'
import { isWebLink } from '@/lib/pages/integrations'
import { change, latestByAccount } from '@/lib/pages/analytics'

import { DataTable, Excluded, useNumbers } from './shared'

const GROUPS = ['platform', 'brand', 'campaign', 'account'] as const
type Group = (typeof GROUPS)[number]

const report = <T,>(workspaceId: string, name: string, params: unknown, queryFn: (workspaceId: string) => Promise<T>) =>
  queryOptions({ queryKey: ['workspaces', workspaceId, 'analytics', name, params], queryFn: () => queryFn(workspaceId) })

// What each report asks for, for its panel and for the tab that opens it.
const overviewReport = (ws: string, filter: AnalyticsFilter) => report(ws, 'overview', filter, (id) => analyticsApi.overview(id, filter))
const topReport = (ws: string, filter: AnalyticsFilter, metric: Metric) => report(ws, 'top', { ...filter, metric }, (id) => analyticsApi.topPosts(id, filter, metric))
const bestReport = (ws: string, filter: AnalyticsFilter) => report(ws, 'best', filter, (id) => analyticsApi.bestTimes(id, filter))
const compareReport = (ws: string, filter: AnalyticsFilter, by: Group) => report(ws, 'compare', { ...filter, by }, (id) => analyticsApi.compare(id, filter, by))
const accountsReport = (ws: string, filter: AnalyticsFilter) => report(ws, 'accounts', filter, (id) => analyticsApi.accounts(id, filter))
const usageReport = (ws: string, filter: AnalyticsFilter) => report(ws, 'usage', filter, (id) => analyticsApi.usage(id, filter))

// What the ranking and the comparison start with.
const FIRST_METRIC: Metric = 'engagements'
const FIRST_GROUP: Group = 'platform'

export type ReportTab = 'overview' | 'topPosts' | 'bestTimes' | 'compare' | 'accounts' | 'usage'

/** Asks for the report a tab opens with. */
export function prefetchReport(client: QueryClient, workspaceId: string, tab: ReportTab, filter: AnalyticsFilter) {
  switch (tab) {
    case 'overview':
      return client.prefetchQuery(overviewReport(workspaceId, filter))
    case 'topPosts':
      return client.prefetchQuery(topReport(workspaceId, filter, FIRST_METRIC))
    case 'bestTimes':
      return client.prefetchQuery(bestReport(workspaceId, filter))
    case 'compare':
      return client.prefetchQuery(compareReport(workspaceId, filter, FIRST_GROUP))
    case 'accounts':
      return client.prefetchQuery(accountsReport(workspaceId, filter))
    case 'usage':
      return client.prefetchQuery(usageReport(workspaceId, filter))
  }
}

function useReport<T>(options: (workspaceId: string) => ReturnType<typeof report<T>>) {
  const { workspaceId } = useApp()
  return useQuery({ ...options(workspaceId), placeholderData: keepInWorkspace(workspaceId) })
}

function Pending({ query, children }: { query: UseQueryResult<unknown>; children: () => React.ReactNode }) {
  if (query.isPending) return <LoadingState rows={4} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  return <Kept busy={query.isPlaceholderData}>{children()}</Kept>
}

export function OverviewPanel({ filter }: { filter: AnalyticsFilter }) {
  const { dict, t } = useI18n()
  const copy = dict.analyticsPage
  const numbers = useNumbers()
  const query = useReport((ws) => overviewReport(ws, filter))
  return (
    <Pending query={query}>
      {() => {
        const { current, previous, excluded_providers } = query.data!
        return (
          <div className="space-y-4">
            <Excluded providers={excluded_providers} />
            <p className="text-sm text-muted-foreground">{t(copy.postsInPeriod, { count: current.posts_published })}</p>
            {current.posts === 0 && previous.posts === 0 ? <EmptyState art="analytics" icon={ChartColumnIcon} title={copy.emptyTitle} description={copy.emptyBody} /> : null}
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              {METRICS.map((metric) => (
                <li key={metric} className="space-y-1 rounded-lg border border-border bg-card p-4">
                  <h3 className="text-sm text-muted-foreground">{copy.metrics[metric]}</h3>
                  <p className="tabular text-2xl font-semibold">{numbers.count(current.metrics[metric])}</p>
                  <p className="text-xs text-muted-foreground">{t(copy.previous, { value: numbers.count(previous.metrics[metric]), change: numbers.percent(change(current.metrics[metric], previous.metrics[metric])) })}</p>
                  <p className="text-xs text-muted-foreground">{t(copy.reporting, { count: current.reporting[metric] ?? 0 })}</p>
                </li>
              ))}
            </ul>
            <p className="text-xs text-muted-foreground">{copy.naNote}</p>
          </div>
        )
      }}
    </Pending>
  )
}

export function TopPostsPanel({ filter }: { filter: AnalyticsFilter }) {
  const { dict } = useI18n()
  const copy = dict.analyticsPage
  const numbers = useNumbers()
  const [metric, setMetric] = useState<Metric>(FIRST_METRIC)
  const query = useReport((ws) => topReport(ws, filter, metric))
  // The rows on screen are still ranked by the metric they were asked with.
  const shown = useAnswered(metric, query.isPlaceholderData)
  return (
    <div className="space-y-4">
      <NativeSelect aria-label={copy.metric} value={metric} onChange={(event) => setMetric(event.target.value as Metric)}>
        {METRICS.map((value) => (
          <NativeSelectOption key={value} value={value}>
            {copy.metrics[value]}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <Pending query={query}>
        {() => (
          <>
            <Excluded providers={query.data!.excluded_providers} />
            {query.data!.posts.length === 0 ? (
              <EmptyState icon={ChartColumnIcon} title={copy.emptyTitle} description={copy.emptyBody} />
            ) : (
              <DataTable label={copy.tabs.topPosts} head={[copy.post, copy.published, copy.metrics[shown]]}>
                {query.data!.posts.map((post) => (
                  <tr key={post.target_id}>
                    <th scope="row">
                      <span className="flex items-center gap-2">
                        <ProviderMark provider={post.provider} />
                        <span className="min-w-0">
                          <span dir="auto" className="block break-words">{post.title || dict.postList.untitled}</span>
                          <span dir="auto" className="block text-xs text-muted-foreground">{post.account_name}</span>
                        </span>
                        {post.external_url && isWebLink(post.external_url) ? (
                          <a href={post.external_url} target="_blank" rel="noopener noreferrer" aria-label={copy.open}>
                            <ExternalLink className="size-4" aria-hidden />
                          </a>
                        ) : null}
                      </span>
                    </th>
                    <td>
                      <Time value={post.published_at} style="date" />
                    </td>
                    <td className="tabular">{numbers.count(post.metrics[shown])}</td>
                  </tr>
                ))}
              </DataTable>
            )}
          </>
        )}
      </Pending>
    </div>
  )
}

export function BestTimesPanel({ filter }: { filter: AnalyticsFilter }) {
  const { dict, t, locale } = useI18n()
  const copy = dict.analyticsPage
  const numbers = useNumbers()
  const query = useReport((ws) => bestReport(ws, filter))
  // 2023-12-31 was a Sunday, matching the API's weekday 0.
  const weekday = (day: number) => new Intl.DateTimeFormat(intlLocale(locale), { weekday: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2023, 11, 31 + day)))
  const hour = (value: number) => formatClock(`${value % 24}:00`, locale)
  const label = (slot: TimeSlot) =>
    [slot.weekday === null ? '' : weekday(slot.weekday), slot.hour_from === null || slot.hour_to === null ? '' : `${hour(slot.hour_from)}–${hour(slot.hour_to)}`].filter(Boolean).join(' · ')
  const table = (title: string, slots: TimeSlot[]) =>
    slots.length === 0 ? null : (
      <div className="space-y-2">
        <h3 className="font-semibold">{title}</h3>
        <DataTable label={title} head={[copy.when, copy.score, copy.postCount]}>
          {slots.map((slot) => (
            <tr key={label(slot)}>
              <th scope="row">{label(slot)}</th>
              <td className="tabular">{numbers.count(Math.round(slot.score * 100) / 100)}</td>
              <td className="tabular">{numbers.count(slot.posts)}</td>
            </tr>
          ))}
        </DataTable>
      </div>
    )
  return (
    <Pending query={query}>
      {() => {
        const data = query.data!
        return (
          <div className="space-y-4">
            <Excluded providers={data.excluded_providers} />
            <p className="text-sm text-muted-foreground">{t(copy.analysed, { count: data.posts_analysed })}</p>
            {!data.enough_data ? <EmptyState icon={ChartColumnIcon} title={copy.notEnoughTitle} description={copy.notEnoughBody} /> : null}
            {data.level === 'time_of_day' ? <p className="text-sm text-muted-foreground">{copy.timeOfDayOnly}</p> : null}
            {table(copy.slots, data.slots)}
            {table(copy.weekdays, data.weekdays)}
            {data.enough_data ? <p className="text-xs text-muted-foreground">{copy.correlation}</p> : null}
          </div>
        )
      }}
    </Pending>
  )
}

const COMPARED: Metric[] = ['views', 'reach', 'likes', 'comments', 'shares', 'engagements']

export function ComparePanel({ filter }: { filter: AnalyticsFilter }) {
  const { dict } = useI18n()
  const copy = dict.analyticsPage
  const numbers = useNumbers()
  const [by, setBy] = useState<Group>(FIRST_GROUP)
  const query = useReport((ws) => compareReport(ws, filter, by))
  const shown = useAnswered(by, query.isPlaceholderData)
  return (
    <div className="space-y-4">
      <NativeSelect aria-label={copy.compareBy} value={by} onChange={(event) => setBy(event.target.value as Group)}>
        {GROUPS.map((value) => (
          <NativeSelectOption key={value} value={value}>
            {copy.groups[value]}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <Pending query={query}>
        {() => (
          <>
            <Excluded providers={query.data!.excluded_providers} />
            {query.data!.groups.length === 0 ? (
              <EmptyState icon={ChartColumnIcon} title={copy.emptyTitle} description={copy.emptyBody} />
            ) : (
              <DataTable label={copy.tabs.compare} head={[copy.groups[shown], copy.postCount, ...COMPARED.map((metric) => copy.metrics[metric])]}>
                {query.data!.groups.map((group) => (
                  <tr key={group.key || group.name}>
                    <th scope="row">{shown === 'platform' ? <ProviderMark provider={group.key || group.name} showLabel /> : group.name || copy.none}</th>
                    <td className="tabular">{numbers.count(group.posts)}</td>
                    {COMPARED.map((metric) => (
                      <td key={metric} className="tabular">
                        {numbers.count(group.metrics[metric])}
                      </td>
                    ))}
                  </tr>
                ))}
              </DataTable>
            )}
          </>
        )}
      </Pending>
    </div>
  )
}

export function AccountsPanel({ filter }: { filter: AnalyticsFilter }) {
  const { dict, locale } = useI18n()
  const copy = dict.analyticsPage
  const numbers = useNumbers()
  const query = useReport((ws) => accountsReport(ws, filter))
  return (
    <Pending query={query}>
      {() => {
        const rows = latestByAccount(query.data!.days)
        return rows.length === 0 ? (
          <EmptyState icon={ChartColumnIcon} title={copy.emptyTitle} description={copy.emptyBody} />
        ) : (
          <DataTable label={copy.tabs.accounts} head={[copy.account, copy.asOf, copy.followers, copy.followerChange, copy.metrics.reach, copy.profileViews]}>
            {rows.map((row) => (
              <tr key={row.social_account_id}>
                <th scope="row">
                  <span className="flex items-center gap-2">
                    <ProviderMark provider={row.provider} />
                    {row.account_name}
                  </span>
                </th>
                <td className="whitespace-nowrap">{formatPlainDate(row.date, locale)}</td>
                <td className="tabular">{numbers.count(row.followers)}</td>
                <td className="tabular">{numbers.count(row.follower_delta)}</td>
                <td className="tabular">{numbers.count(row.reach)}</td>
                <td className="tabular">{numbers.count(row.profile_views)}</td>
              </tr>
            ))}
          </DataTable>
        )
      }}
    </Pending>
  )
}

export function UsagePanel({ filter }: { filter: AnalyticsFilter }) {
  const { dict, locale } = useI18n()
  const copy = dict.analyticsPage
  const numbers = useNumbers()
  const query = useReport((ws) => usageReport(ws, filter))
  return (
    <Pending query={query}>
      {() =>
        query.data!.lines.length === 0 ? (
          <EmptyState icon={GaugeIcon} title={copy.noUsage} />
        ) : (
          <div className="space-y-2">
            <DataTable label={copy.tabs.usage} head={[copy.operation, copy.month, copy.calls, copy.cost]}>
              {query.data!.lines.map((line) => (
                <tr key={`${line.month}-${line.provider}-${line.operation}`}>
                  <th scope="row">
                    <ProviderMark provider={line.provider} showLabel /> · <code className="font-mono text-xs">{line.operation}</code>
                  </th>
                  <td className="whitespace-nowrap">{formatPlainDate(`${line.month}-01`, locale, 'month-year')}</td>
                  <td className="tabular">{numbers.count(line.units)}</td>
                  <td className="tabular">{numbers.usd(line.cost_usd)}</td>
                </tr>
              ))}
            </DataTable>
            <p className="text-xs text-muted-foreground">{copy.costNote}</p>
          </div>
        )
      }
    </Pending>
  )
}
