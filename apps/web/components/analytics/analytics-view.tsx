'use client'

import { useQueryClient } from '@tanstack/react-query'
import { CalendarX as CalendarXIcon, Download } from 'lucide-react'
import { useId, useState } from 'react'

import { useApp, useViewerTimeZone } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ForbiddenState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { DateField } from '@/components/ui/date-field'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { analyticsApi, type AnalyticsFilter } from '@/lib/api/analytics'
import { useCapabilities } from '@/lib/api/content-hooks'
import { onReach } from '@/lib/reach'
import { providerLabel } from '@/lib/composer/capabilities'
import { lastDays } from '@/lib/pages/analytics'

import { AccountsPanel, BestTimesPanel, ComparePanel, OverviewPanel, prefetchReport, TopPostsPanel, UsagePanel } from './panels'

const TABS = ['overview', 'topPosts', 'bestTimes', 'compare', 'accounts', 'usage'] as const

export function AnalyticsView() {
  const { dict } = useI18n()
  const { can } = useApp()
  if (!can('analytics.read')) return <ForbiddenState permission="analytics.read" />
  return (
    <div className="space-y-6">
      <PageHeader title={dict.analyticsPage.title} description={dict.analyticsPage.subtitle} />
      <Reports />
    </div>
  )
}

function Reports() {
  const { dict } = useI18n()
  const copy = dict.analyticsPage
  const id = useId()
  const { workspaceId, selectedBrand } = useApp()
  const queryClient = useQueryClient()
  const timeZone = useViewerTimeZone()
  const [range, setRange] = useState(() => lastDays(new Date(), timeZone))
  const [provider, setProvider] = useState('')
  const [simulated, setSimulated] = useState(false)
  const capabilities = useCapabilities(workspaceId)
  const registered = capabilities.data?.registered_providers ?? []
  const hasMock = registered.includes('mock')
  const filter: AnalyticsFilter = { from: range.from, to: range.to, brand_id: selectedBrand?.id, provider: provider || undefined, simulated: simulated || undefined }
  const invalid = !range.from || !range.to || range.from > range.to

  return (
    <>
      <div className="flex flex-wrap items-start gap-3">
        {(['from', 'to'] as const).map((key) => (
          <div key={key} className="grid w-52 content-start gap-1.5">
            <Label htmlFor={`${id}-${key}`}>{copy[key]}</Label>
            <DateField id={`${id}-${key}`} value={range[key]} onChange={(day) => setRange((current) => ({ ...current, [key]: day }))} />
          </div>
        ))}
        <label className="grid gap-1 text-sm">
          <span className="font-medium">{copy.platform}</span>
          <NativeSelect value={provider} onChange={(event) => setProvider(event.target.value)}>
            <NativeSelectOption value="">{copy.allPlatforms}</NativeSelectOption>
            {registered.map((value) => (
              <NativeSelectOption key={value} value={value}>
                {providerLabel(value, dict)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </label>
        {hasMock ? (
          <label className="flex items-center gap-2 self-end py-2 text-sm">
            <input type="checkbox" checked={simulated} onChange={(event) => setSimulated(event.target.checked)} className="size-4 accent-[var(--primary)]" />
            {copy.simulated}
          </label>
        ) : null}
        {!invalid ? (
          <div className="ms-auto flex flex-wrap gap-2 self-end" role="group" aria-label={copy.export}>
            {(['csv', 'xlsx', 'pdf'] as const).map((format) => (
              <a key={format} href={analyticsApi.exportUrl(workspaceId, filter, format)} download className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                <Download aria-hidden />
                {format.toUpperCase()}
              </a>
            ))}
          </div>
        ) : null}
      </div>
      {simulated ? <p className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">{copy.simulatedNote}</p> : null}
      {invalid ? (
        <EmptyState icon={CalendarXIcon} title={copy.badRange} />
      ) : (
        <Tabs defaultValue="overview">
          <TabsList>
            {TABS.map((tab) => (
              <TabsTrigger key={tab} value={tab} className="px-3" {...onReach(() => prefetchReport(queryClient, workspaceId, tab, filter))}>
                {copy.tabs[tab]}
              </TabsTrigger>
            ))}
          </TabsList>
          <TabsContent value="overview" className="pt-4">
            <OverviewPanel filter={filter} />
          </TabsContent>
          <TabsContent value="topPosts" className="pt-4">
            <TopPostsPanel filter={filter} />
          </TabsContent>
          <TabsContent value="bestTimes" className="pt-4">
            <BestTimesPanel filter={filter} />
          </TabsContent>
          <TabsContent value="compare" className="pt-4">
            <ComparePanel filter={filter} />
          </TabsContent>
          <TabsContent value="accounts" className="pt-4">
            <AccountsPanel filter={filter} />
          </TabsContent>
          <TabsContent value="usage" className="pt-4">
            <UsagePanel filter={filter} />
          </TabsContent>
        </Tabs>
      )}
    </>
  )
}
