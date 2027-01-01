'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { History, KeyRound, Pause, Pencil, Play, Plus, ScanEye, Trash2, Workflow as WorkflowIcon } from 'lucide-react'
import { useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { Glyph } from '@/components/common/glyph'
import { actionIcon, triggerIcon } from '@/lib/icons/map'
import { IconButton } from '@/components/common/icon-button'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { PlanNotice } from '@/components/billing/plan-notice'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { BrandDot, ToneBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { showAddress } from '@/lib/address'
import { automationApi, type Automation } from '@/lib/api/automation'
import { unreadable } from '@/lib/api/query-state'
import { automationsQuery, automationWebhooksQuery } from '@/lib/api/queries'
import { errorMessage } from '@/lib/errors'
import { useKeptTabs } from '@/lib/hooks/use-kept-tabs'
import { onReach } from '@/lib/reach'

import { RuleForm } from './rule-form'
import { DryRunDialog, RunsDialog } from './run-dialogs'
import { SecretDialog } from './secret-dialog'
import { WebhooksPanel } from './webhooks-panel'

export function AutomationView() {
  const { dict } = useI18n()
  const copy = dict.automationPage
  const { workspaceId, can } = useApp()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState<'rules' | 'webhooks'>(useSearchParams().get('tab') === 'webhooks' ? 'webhooks' : 'rules')
  const kept = useKeptTabs(tab)
  if (!can('automation.read')) return <ForbiddenState permission="automation.read" />
  return (
    <div className="space-y-6">
      <PageHeader title={copy.title} description={copy.subtitle} />
      <PlanNotice feature="automation" />
      {can('automation.manage') ? (
        <Tabs value={tab} onValueChange={(next) => setTab(next === 'webhooks' ? 'webhooks' : 'rules')}>
          <TabsList>
            <TabsTrigger value="rules" {...onReach(() => queryClient.prefetchQuery(automationsQuery(workspaceId)))}>
              {copy.tabs.rules}
            </TabsTrigger>
            <TabsTrigger value="webhooks" {...onReach(() => queryClient.prefetchQuery(automationWebhooksQuery(workspaceId)))}>
              {copy.tabs.webhooks}
            </TabsTrigger>
          </TabsList>
          <TabsContent value="rules" className="pt-4">
            <Rules />
          </TabsContent>
          <TabsContent {...kept('webhooks')} className="pt-4 data-[state=inactive]:hidden">
            <WebhooksPanel />
          </TabsContent>
        </Tabs>
      ) : (
        <Rules />
      )}
    </div>
  )
}

function Rules() {
  const { dict } = useI18n()
  const copy = dict.automationPage
  const { workspaceId, brands, selectedBrand, can } = useApp()
  const canManage = can('automation.manage')
  const query = useQuery(automationsQuery(workspaceId))
  const [editing, setEditing] = useState<Automation | 'new' | null>(null)
  const [secret, setSecret] = useState<Automation | null>(null)
  const historyId = useSearchParams().get('history')
  const rules = (query.data ?? []).filter((rule) => !selectedBrand || rule.brand_id === selectedBrand.id)
  return (
    <div className="space-y-4">
      {canManage && brands.length > 0 ? (
        <Button type="button" size="sm" onClick={() => setEditing('new')}>
          <Plus aria-hidden />
          {copy.add}
        </Button>
      ) : null}
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : rules.length === 0 ? (
        <EmptyState art="automation" icon={WorkflowIcon} title={copy.emptyTitle} description={copy.emptyBody} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {rules.map((rule) => (
            <RuleRow key={rule.id} rule={rule} onEdit={() => setEditing(rule)} onSecret={setSecret} />
          ))}
        </ul>
      )}
      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{editing === 'new' ? copy.add : copy.edit}</DialogTitle>
            <DialogDescription>{copy.formIntro}</DialogDescription>
          </DialogHeader>
          {editing ? <RuleForm rule={editing === 'new' ? null : editing} onDone={() => setEditing(null)} onSecret={setSecret} /> : null}
        </DialogContent>
      </Dialog>
      {/* Opened from a notification about one rule, whatever brand is chosen above. */}
      <RunsDialog rule={query.data?.find((rule) => rule.id === historyId) ?? null} onClose={() => showAddress('/automation')} />
      <SecretDialog value={secret ? { url: secret.webhook_path, secret: secret.webhook_secret } : null} onClose={() => setSecret(null)} />
    </div>
  )
}

function RuleRow({ rule, onEdit, onSecret }: { rule: Automation; onEdit: () => void; onSecret: (rule: Automation) => void }) {
  const { dict, t } = useI18n()
  const copy = dict.automationPage
  const { workspaceId, brands, can } = useApp()
  const queryClient = useQueryClient()
  const canManage = can('automation.manage')
  const brand = brands.find((entry) => entry.id === rule.brand_id)
  const [dialog, setDialog] = useState<'delete' | 'rotate' | 'dry' | 'runs' | null>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'automations'] })
  const onError = (error: unknown) => toast.error(errorMessage(error, dict))
  const pause = useMutation({ mutationFn: () => automationApi.setPaused(workspaceId, rule.id, rule.status !== 'paused'), onSuccess: refresh, onError })
  const remove = useMutation({
    mutationFn: () => automationApi.remove(workspaceId, rule.id),
    onSuccess: async () => {
      toast.success(copy.deleted)
      setDialog(null)
      await refresh()
    },
    onError,
  })
  const rotate = useMutation({
    gcTime: 0,
    mutationFn: async () => {
      const result = await automationApi.rotateSecret(workspaceId, rule.id)
      if (result.webhook_secret) onSecret(result)
    },
    onSuccess: () => setDialog(null),
    onError,
  })
  const triggers = copy.triggers as Record<string, string>
  const actions = copy.actions as Record<string, string>
  return (
    <li className="space-y-3 px-4 py-4 text-sm">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 space-y-1">
          <p dir="auto" className="font-medium break-words">{rule.name}</p>
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
            {brand ? (
              <span className="flex items-center gap-1.5">
                <BrandDot color={brand.color} />
                <bdi>{brand.name}</bdi>
              </span>
            ) : null}
            <span className="flex items-center gap-1">
              <Glyph icon={triggerIcon(rule.trigger_type)} className="size-3.5 shrink-0" />
              {triggers[rule.trigger_type] ?? rule.trigger_type}
            </span>
            {rule.actions.map((action, index) => {
              return (
                <span key={index} className="flex items-center gap-1">
                  <Glyph icon={actionIcon(action.type)} className="size-3.5 shrink-0" />
                  {actions[action.type] ?? action.type}
                </span>
              )
            })}
            {rule.last_run_at ? (
              <span>
                {copy.lastRun} <Time value={rule.last_run_at} />
              </span>
            ) : null}
          </p>
        </div>
        <ToneBadge tone={rule.status === 'active' ? 'success' : 'muted'} status={rule.status}>{rule.status === 'active' ? copy.active : copy.paused}</ToneBadge>
      </div>
      <div className="flex flex-wrap gap-2">
        <IconButton variant="outline" label={copy.history} icon={History} onClick={() => setDialog('runs')} />
        {canManage ? (
          <>
            <IconButton variant="outline" label={copy.dryRun} icon={ScanEye} onClick={() => setDialog('dry')} />
            <IconButton variant="outline" label={rule.status === 'paused' ? copy.resume : copy.pause} icon={rule.status === 'paused' ? Play : Pause} disabled={pause.isPending} onClick={() => pause.mutate()} />
            <IconButton variant="outline" label={dict.common.edit} icon={Pencil} onClick={onEdit} />
            {rule.trigger_type === 'webhook_received' ? (
              <IconButton variant="outline" label={copy.rotate} icon={KeyRound} onClick={() => setDialog('rotate')} />
            ) : null}
            <IconButton label={dict.common.delete} icon={Trash2} destructive onClick={() => setDialog('delete')} />
          </>
        ) : null}
      </div>
      <ConfirmDialog open={dialog === 'delete'} onOpenChange={(open) => setDialog(open ? 'delete' : null)} title={t(copy.deleteTitle, { name: rule.name })} description={copy.deleteBody} confirmLabel={dict.common.delete} pending={remove.isPending} onConfirm={() => remove.mutate()} />
      <ConfirmDialog open={dialog === 'rotate'} onOpenChange={(open) => setDialog(open ? 'rotate' : null)} title={copy.rotateTitle} description={copy.rotateBody} confirmLabel={copy.rotate} pending={rotate.isPending} onConfirm={() => rotate.mutate()} />
      <DryRunDialog rule={dialog === 'dry' ? rule : null} onClose={() => setDialog(null)} />
      <RunsDialog rule={dialog === 'runs' ? rule : null} onClose={() => setDialog(null)} />
    </li>
  )
}
