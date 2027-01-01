'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Eye, KeyRound, Loader2, Pause, Pencil, Play, PlugZap, Plus, RefreshCw, Rss as RssIcon, ShieldOff, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { Waiting } from '@/components/common/waiting'
import type { LucideIcon } from '@/lib/icons/map'
import { IconButton } from '@/components/common/icon-button'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { BrandDot, ToneBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { integrationsApi, type Integration } from '@/lib/api/integrations'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { codeText } from '@/lib/i18n/server-text'

import { IntegrationForm, integrationsKey } from './integration-form'
import { SheetDialog } from './sheet-dialog'
import { SecretDialog } from './secret-dialog'

export function ConnectionsPanel() {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand } = useApp()
  const copy = dict.integrationsPage
  const query = useQuery({ queryKey: integrationsKey(workspaceId), queryFn: () => integrationsApi.list(workspaceId) })
  const [editing, setEditing] = useState<Integration | 'new' | null>(null)
  const [secret, setSecret] = useState<Integration | null>(null)
  const items = (query.data ?? []).filter((item) => !selectedBrand || item.brand_id === selectedBrand.id)

  return (
    <div className="space-y-4">
      {brands.length > 0 ? (
        <Button type="button" size="sm" onClick={() => setEditing('new')}>
          <Plus aria-hidden />
          {copy.add}
        </Button>
      ) : (
        <p className="text-sm text-muted-foreground">{copy.needBrand}</p>
      )}
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={RssIcon} title={copy.emptyTitle} description={copy.emptyBody} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {items.map((item) => (
            <ConnectionRow key={item.id} item={item} onEdit={() => setEditing(item)} onSecret={setSecret} />
          ))}
        </ul>
      )}
      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{editing === 'new' ? copy.add : copy.edit}</DialogTitle>
            <DialogDescription>{copy.formIntro}</DialogDescription>
          </DialogHeader>
          {editing ? <IntegrationForm integration={editing === 'new' ? null : editing} onDone={() => setEditing(null)} onSecret={setSecret} /> : null}
        </DialogContent>
      </Dialog>
      <SecretDialog integration={secret} onClose={() => setSecret(null)} />
    </div>
  )
}

function ConnectionRow({ item, onEdit, onSecret }: { item: Integration; onEdit: () => void; onSecret: (integration: Integration) => void }) {
  const { dict, t } = useI18n()
  const { workspaceId, brands } = useApp()
  const queryClient = useQueryClient()
  const copy = dict.integrationsPage
  const brand = brands.find((entry) => entry.id === item.brand_id)
  const [dialog, setDialog] = useState<'delete' | 'rotate' | 'revoke' | 'sheet' | null>(null)
  const sheet = item.type === 'google_sheets'
  const [revokeNow, setRevokeNow] = useState(false)
  const revokeId = useId()
  const refresh = () => queryClient.invalidateQueries({ queryKey: integrationsKey(workspaceId) })
  const onError = (error: unknown) => toast.error(errorMessage(error, dict))

  const test = useMutation({
    mutationFn: () => integrationsApi.test(workspaceId, item.id),
    onSuccess: async (result) => {
      if (result.connected) toast.success(copy.testOk, { description: result.name || undefined })
      else toast.error(copy.testFailed, { description: result.error || undefined })
      await refresh()
    },
    onError,
  })
  const sync = useMutation({
    mutationFn: () => integrationsApi.sync(workspaceId, item.id),
    onSuccess: async (result) => {
      if (result.error) toast.error(copy.syncFailed, { description: result.error })
      else toast.success(t(copy.synced, { count: result.new_or_changed, failed: result.failed }))
      await queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'articles'] })
      await refresh()
    },
    onError,
  })
  const setStatus = useMutation({
    mutationFn: (status: 'active' | 'paused') => integrationsApi.update(workspaceId, item.id, { status }),
    onSuccess: refresh,
    onError,
  })
  const remove = useMutation({
    mutationFn: () => integrationsApi.remove(workspaceId, item.id),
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
      const result = await integrationsApi.rotateSecret(workspaceId, item.id, revokeNow)
      if (result.webhook_secret) onSecret(result)
    },
    onSuccess: async () => {
      setDialog(null)
      await refresh()
    },
    onError,
  })
  const revoke = useMutation({
    mutationFn: async () => {
      await integrationsApi.revokePrevious(workspaceId, item.id)
    },
    onSuccess: () => {
      toast.success(copy.revoked)
      setDialog(null)
    },
    onError,
  })

  const action = (label: string, icon: LucideIcon, onClick: () => void, pending = false, destructive = false) => (
    <IconButton variant="outline" label={label} icon={icon} pendingIcon={Loader2} pending={pending} destructive={destructive} onClick={onClick} />
  )

  return (
    <li className="space-y-3 px-4 py-4 text-sm">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 space-y-1">
          <p dir="auto" className="font-medium break-words">{item.name}</p>
          <p className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
            {brand ? (
              <span className="flex items-center gap-1.5">
                <BrandDot color={brand.color} />
                <bdi>{brand.name}</bdi>
              </span>
            ) : null}
            <span>{(copy.types as Record<string, string>)[item.type] ?? item.type}</span>
            {item.base_url ? <span className="break-all">{item.base_url}</span> : null}
            {item.last_synced_at ? (
              <span>
                {copy.lastSynced} <Time value={item.last_synced_at} />
              </span>
            ) : null}
          </p>
          {item.last_error ? <p className="text-xs break-words text-destructive">{codeText(dict.errors.codes, item.reason_code, {}, dict) ?? item.last_error}</p> : null}
        </div>
        <ToneBadge tone={item.status === 'active' ? 'success' : item.status === 'paused' ? 'muted' : 'danger'} status={item.status}>{(copy.statuses as Record<string, string>)[item.status] ?? item.status}</ToneBadge>
      </div>
      <div className="flex flex-wrap gap-2">
        {action(copy.test, PlugZap, () => test.mutate(), test.isPending)}
        {(item.type === 'rss' || sheet) && item.status === 'active' ? action(sheet ? copy.syncSheet : copy.sync, RefreshCw, () => sync.mutate(), sync.isPending) : null}
        {sheet ? action(item.status === 'active' ? copy.sheet.look : copy.sheet.turnOn, item.status === 'active' ? Eye : Play, () => setDialog('sheet')) : null}
        {/* A sheet is turned on only after its preview has been seen. */}
        {sheet && item.status !== 'active' ? null : action(item.status === 'paused' ? copy.resume : copy.pause, item.status === 'paused' ? Play : Pause, () => setStatus.mutate(item.status === 'paused' ? 'active' : 'paused'), setStatus.isPending)}
        {action(dict.common.edit, Pencil, onEdit)}
        {item.webhook_path ? action(copy.rotate, KeyRound, () => { setRevokeNow(false); setDialog('rotate') }) : null}
        {item.webhook_path ? action(copy.revoke, ShieldOff, () => setDialog('revoke')) : null}
        <IconButton label={dict.common.delete} icon={Trash2} destructive onClick={() => setDialog('delete')} />
      </div>
      {sheet ? <SheetDialog integration={item} open={dialog === 'sheet'} onClose={() => setDialog(null)} /> : null}
      <ConfirmDialog open={dialog === 'delete'} onOpenChange={(open) => setDialog(open ? 'delete' : null)} title={t(copy.deleteTitle, { name: item.name })} description={copy.deleteBody} confirmLabel={dict.common.delete} onConfirm={() => remove.mutate()} pending={remove.isPending} />
      <ConfirmDialog open={dialog === 'revoke'} onOpenChange={(open) => setDialog(open ? 'revoke' : null)} title={copy.revokeTitle} description={copy.revokeBody} confirmLabel={copy.revoke} onConfirm={() => revoke.mutate()} pending={revoke.isPending} />
      <Dialog open={dialog === 'rotate'} onOpenChange={(open) => setDialog(open ? 'rotate' : null)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{copy.rotateTitle}</DialogTitle>
            <DialogDescription>{copy.rotateBody}</DialogDescription>
          </DialogHeader>
          <div className="flex items-start gap-2">
            <Checkbox id={revokeId} checked={revokeNow} onCheckedChange={(value) => setRevokeNow(value === true)} />
            <Label htmlFor={revokeId} className="text-sm leading-snug font-normal">
              {copy.revokeNow}
            </Label>
          </div>
          <DialogFooter>
            <Button type="button" disabled={rotate.isPending} onClick={() => rotate.mutate()}>
              <Waiting pending={rotate.isPending}>{copy.rotate}</Waiting>
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </li>
  )
}
