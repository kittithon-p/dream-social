'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bot as BotIcon, Gauge as GaugeIcon, Pencil, Plus, Trash2 } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'

import { IconButton } from '@/components/common/icon-button'
import { useApp, useViewerTimeZone } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { PlanNotice } from '@/components/billing/plan-notice'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { DataTable, useNumbers } from '@/components/analytics/shared'
import { ToneBadge } from '@/components/posts/status-badge'
import { Kept } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { MonthField } from '@/components/ui/date-field'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { aiApi, type AiProvider } from '@/lib/api/ai'
import { keepInWorkspace } from '@/lib/api/content-hooks'
import { unreadable } from '@/lib/api/query-state'
import { aiProvidersQuery, aiUsageQuery } from '@/lib/api/queries'
import { errorMessage } from '@/lib/errors'
import { useAnswered } from '@/lib/hooks/use-answered'
import { spendByBrand } from '@/lib/pages/ai'
import { lastDays } from '@/lib/pages/analytics'
import { onReach } from '@/lib/reach'

import { ProviderForm } from './provider-form'

/** The month the budget tab opens with. */
const currentMonth = (timeZone: string) => lastDays(new Date(), timeZone).to.slice(0, 7)

export function AiView() {
  const { dict } = useI18n()
  const copy = dict.aiPage
  const { workspaceId, selectedBrand, can } = useApp()
  const queryClient = useQueryClient()
  const timeZone = useViewerTimeZone()
  const canManage = can('settings.manage')
  const canUsage = can('analytics.read')
  if (!canManage && !canUsage) return <ForbiddenState permission="settings.manage" />
  return (
    <div className="space-y-6">
      <PageHeader title={copy.title} description={copy.subtitle} />
      <PlanNotice feature="ai" />
      <Tabs defaultValue={canManage ? 'providers' : 'budget'}>
        <TabsList>
          {canManage ? <TabsTrigger value="providers" {...onReach(() => queryClient.prefetchQuery(aiProvidersQuery(workspaceId)))}>{copy.tabs.providers}</TabsTrigger> : null}
          {canUsage ? <TabsTrigger value="budget" {...onReach(() => queryClient.prefetchQuery(aiUsageQuery(workspaceId, currentMonth(timeZone), selectedBrand?.id)))}>{copy.tabs.budget}</TabsTrigger> : null}
        </TabsList>
        {canManage ? (
          <TabsContent value="providers" className="pt-4">
            <Providers />
          </TabsContent>
        ) : null}
        {canUsage ? (
          <TabsContent value="budget" className="pt-4">
            <Budget />
          </TabsContent>
        ) : null}
      </Tabs>
    </div>
  )
}

function Providers() {
  const { dict, t } = useI18n()
  const copy = dict.aiPage
  const { workspaceId } = useApp()
  const queryClient = useQueryClient()
  const numbers = useNumbers()
  const query = useQuery(aiProvidersQuery(workspaceId))
  const [editing, setEditing] = useState<AiProvider | 'new' | null>(null)
  const [deleting, setDeleting] = useState<AiProvider | null>(null)
  const remove = useMutation({
    mutationFn: (id: string) => aiApi.removeProvider(workspaceId, id),
    onSuccess: async () => {
      toast.success(copy.deleted)
      setDeleting(null)
      await queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'ai'] })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <div className="space-y-4">
      <Button type="button" size="sm" onClick={() => setEditing('new')}>
        <Plus aria-hidden />
        {copy.add}
      </Button>
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data.length === 0 ? (
        <EmptyState icon={BotIcon} title={copy.emptyTitle} description={copy.emptyBody} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {query.data.map((provider) => (
            <li key={provider.id} className="space-y-2 px-4 py-4 text-sm">
              <div className="flex flex-wrap items-center gap-2">
                <p dir="auto" className="min-w-0 flex-1 font-medium break-words">{provider.name}</p>
                {provider.is_default ? <ToneBadge tone="info" status="default">{copy.defaultBadge}</ToneBadge> : null}
                <ToneBadge tone={provider.enabled ? 'success' : 'muted'} status={provider.enabled ? 'on' : 'off'}>{provider.enabled ? copy.on : copy.off}</ToneBadge>
              </div>
              <p className="text-xs text-muted-foreground">
                {(copy.types as Record<string, string>)[provider.provider] ?? provider.provider} · {provider.has_api_key ? copy.keySetShort : copy.noKey}
              </p>
              <ul className="text-xs text-muted-foreground">
                {provider.models.map((model) => (
                  <li key={model.name}>
                    <code className="font-mono">{model.name}</code>{' '}
                    {model.input_usd_per_mtok === undefined || model.output_usd_per_mtok === undefined
                      ? copy.priceUnknown
                      : t(copy.prices, { input: numbers.usd(model.input_usd_per_mtok), output: numbers.usd(model.output_usd_per_mtok) })}
                  </li>
                ))}
              </ul>
              <div className="flex gap-2">
                <IconButton variant="outline" label={dict.common.edit} icon={Pencil} onClick={() => setEditing(provider)} />
                <IconButton label={dict.common.delete} icon={Trash2} destructive onClick={() => setDeleting(provider)} />
              </div>
            </li>
          ))}
        </ul>
      )}
      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{editing === 'new' ? copy.add : copy.edit}</DialogTitle>
            <DialogDescription>{copy.formIntro}</DialogDescription>
          </DialogHeader>
          {editing ? <ProviderForm provider={editing === 'new' ? null : editing} onDone={() => setEditing(null)} /> : null}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={t(copy.deleteTitle, { name: deleting?.name ?? '' })}
        description={copy.deleteBody}
        confirmLabel={dict.common.delete}
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
      />
    </div>
  )
}

function Budget() {
  const { dict } = useI18n()
  const copy = dict.aiPage
  const { workspaceId, brands, selectedBrand } = useApp()
  const timeZone = useViewerTimeZone()
  const numbers = useNumbers()
  const [month, setMonth] = useState(() => currentMonth(timeZone))
  const query = useQuery({ ...aiUsageQuery(workspaceId, month, selectedBrand?.id), placeholderData: keepInWorkspace(workspaceId) })
  // The brands listed are those of the figures on screen, or a new choice would read as nothing spent.
  const answeredBrand = useAnswered(selectedBrand, query.isPlaceholderData)
  const spend = spendByBrand(query.data ?? [])
  const shown = answeredBrand ? [answeredBrand] : brands.filter((brand) => brand.status === 'active')
  const tasks = copy.tasks as Record<string, string>
  return (
    <div className="space-y-4">
      <fieldset>
        <legend className="mb-1.5 text-sm font-medium">{copy.month}</legend>
        <MonthField value={month} onChange={setMonth} />
      </fieldset>
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : (
        <Kept busy={query.isPlaceholderData} className="space-y-4">
          {shown.length > 0 ? (
            <DataTable label={copy.budgetPerBrand} head={[copy.brand, copy.budget, copy.spent]}>
              {shown.map((brand) => (
                <tr key={brand.id}>
                  <th scope="row">
                    <Link href={`/brands/${brand.id}`} className="hover:underline">
                      <bdi>{brand.name}</bdi>
                    </Link>
                  </th>
                  <td className="tabular">{brand.ai_settings.monthly_budget_usd > 0 ? numbers.usd(brand.ai_settings.monthly_budget_usd) : copy.noPaidCalls}</td>
                  <td className="tabular">
                    {numbers.usd(spend.get(brand.id)?.usd ?? 0)}
                    {spend.get(brand.id)?.unknown ? ` + ${copy.unknownCost}` : ''}
                  </td>
                </tr>
              ))}
            </DataTable>
          ) : null}
          <p className="text-xs text-muted-foreground">{copy.budgetNote}</p>
          {query.data.length === 0 ? (
            <EmptyState icon={GaugeIcon} title={copy.noUsage} />
          ) : (
            <DataTable label={copy.usage} head={[copy.task, copy.modelName, copy.outcome, copy.calls, copy.tokens, copy.cost]}>
              {query.data.map((row, index) => (
                <tr key={index}>
                  <th scope="row">{tasks[row.task] ?? row.task}</th>
                  <td>
                    <code className="font-mono text-xs">{row.model}</code>
                  </td>
                  <td>{(copy.outcomes as Record<string, string>)[row.status] ?? row.status}</td>
                  <td className="tabular">{numbers.count(row.calls)}</td>
                  <td className="tabular">{numbers.count(row.input_tokens + row.output_tokens)}</td>
                  <td className="tabular">{numbers.usd(row.cost_usd)}</td>
                </tr>
              ))}
            </DataTable>
          )}
        </Kept>
      )}
    </div>
  )
}
