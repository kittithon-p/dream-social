'use client'

import { useQueryClient } from '@tanstack/react-query'

import { useApp } from '@/components/app/app-context'
import { PlanNotice } from '@/components/billing/plan-notice'
import { PageHeader } from '@/components/common/page-header'
import { ForbiddenState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { articlesQuery, eventWebhooksQuery, integrationsQuery } from '@/lib/api/queries'
import { onReach } from '@/lib/reach'

import { ArticlesPanel } from './articles-panel'
import { ConnectionsPanel } from './connections-panel'
import { EventWebhooksPanel } from './event-webhooks-panel'

export function IntegrationsView() {
  const { dict } = useI18n()
  const { workspaceId, selectedBrand, can } = useApp()
  const queryClient = useQueryClient()
  const canManage = can('integrations.manage')
  const canRead = can('posts.read')
  if (!canManage && !canRead) return <ForbiddenState permission="integrations.manage" />
  const copy = dict.integrationsPage
  return (
    <div className="space-y-6">
      <PageHeader title={copy.title} description={copy.subtitle} />
      <PlanNotice feature="integrations" />
      <Tabs defaultValue={canManage ? 'connections' : 'articles'}>
        <TabsList>
          {canManage ? <TabsTrigger value="connections" {...onReach(() => queryClient.prefetchQuery(integrationsQuery(workspaceId)))}>{copy.tabs.connections}</TabsTrigger> : null}
          {canRead ? <TabsTrigger value="articles" {...onReach(() => queryClient.prefetchInfiniteQuery(articlesQuery(workspaceId, { brand_id: selectedBrand?.id, status: '' })))}>{copy.tabs.articles}</TabsTrigger> : null}
          {canManage ? <TabsTrigger value="webhooks" {...onReach(() => queryClient.prefetchQuery(eventWebhooksQuery(workspaceId)))}>{dict.eventWebhooks.tab}</TabsTrigger> : null}
        </TabsList>
        {canManage ? (
          <TabsContent value="connections" className="pt-4">
            <ConnectionsPanel />
          </TabsContent>
        ) : null}
        {canRead ? (
          <TabsContent value="articles" className="pt-4">
            <ArticlesPanel />
          </TabsContent>
        ) : null}
        {canManage ? (
          <TabsContent value="webhooks" className="pt-4">
            <EventWebhooksPanel />
          </TabsContent>
        ) : null}
      </Tabs>
    </div>
  )
}
