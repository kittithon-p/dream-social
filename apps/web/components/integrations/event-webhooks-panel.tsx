'use client'

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { History, KeyRound, Play, Plus, Power, RefreshCw, Trash2, Webhook, X } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { Field } from '@/components/common/field'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { CopyButton } from '@/components/common/copy-button'
import { IconButton } from '@/components/common/icon-button'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { WaitingText } from '@/components/common/waiting'
import { ToneBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { AlertDialog, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { EVENT_NAMES, eventWebhooksApi, type EventDelivery, type EventWebhook } from '@/lib/api/event-webhooks'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { focusFirstInvalid } from '@/lib/forms/focus-invalid'
import { isHttpsUrl } from '@/lib/pages/integrations'

const hooksKey = (workspaceId: string) => ['workspaces', workspaceId, 'event-webhooks'] as const

export function EventWebhooksPanel() {
  const { dict } = useI18n()
  const { workspaceId, selectedBrand } = useApp()
  const copy = dict.eventWebhooks
  const query = useQuery({ queryKey: hooksKey(workspaceId), queryFn: () => eventWebhooksApi.list(workspaceId) })
  const [adding, setAdding] = useState(false)
  const [secret, setSecret] = useState<EventWebhook | null>(null)
  const items = (query.data ?? []).filter((item) => !selectedBrand || item.brand_id === null || item.brand_id === selectedBrand.id)

  return (
    <div className="space-y-4">
      <p className="max-w-2xl text-sm text-muted-foreground">{copy.intro}</p>
      <Button type="button" size="sm" onClick={() => setAdding(true)}>
        <Plus aria-hidden />
        {copy.add}
      </Button>
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={Webhook} title={copy.emptyTitle} description={copy.emptyBody} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {items.map((item) => (
            <HookRow key={item.id} hook={item} onSecret={setSecret} />
          ))}
        </ul>
      )}
      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{copy.add}</DialogTitle>
            <DialogDescription>{copy.formIntro}</DialogDescription>
          </DialogHeader>
          {adding ? <HookForm onDone={() => setAdding(false)} onSecret={setSecret} /> : null}
        </DialogContent>
      </Dialog>
      <AlertDialog open={secret !== null}>
        <AlertDialogContent>{secret ? <SecretBody key={secret.id + secret.secret} hook={secret} onClose={() => setSecret(null)} /> : null}</AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

function HookForm({ onDone, onSecret }: { onDone: () => void; onSecret: (hook: EventWebhook) => void }) {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand, access } = useApp()
  const copy = dict.eventWebhooks
  const queryClient = useQueryClient()
  const id = useId()
  const active = brands.filter((brand) => brand.status === 'active')
  // Only someone who sees every brand may subscribe to every brand.
  const everyBrand = access?.all_brands ?? false
  const [name, setName] = useState('')
  const [url, setUrl] = useState('')
  const [brandId, setBrandId] = useState(selectedBrand?.id ?? (everyBrand ? '' : (active[0]?.id ?? '')))
  const [events, setEvents] = useState<string[]>(['post.published', 'post.failed'])
  const create = useMutation({
    gcTime: 0,
    mutationFn: () => eventWebhooksApi.create(workspaceId, { brand_id: brandId || null, name: name.trim(), url: url.trim(), events }),
    onSuccess: async (hook) => {
      onDone()
      onSecret(hook)
      await queryClient.invalidateQueries({ queryKey: hooksKey(workspaceId) })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const [tried, setTried] = useState(false)
  const wrong = {
    name: name.trim() === '' ? dict.validation.required : undefined,
    url: isHttpsUrl(url) ? undefined : url.trim() === '' ? dict.validation.required : copy.urlHint,
    events: events.length === 0 ? copy.pickEvent : undefined,
  }
  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        setTried(true)
        if (!wrong.name && !wrong.url && !wrong.events) create.mutate()
        else focusFirstInvalid(event.currentTarget)
      }}
    >
      <Field label={copy.name} error={tried ? wrong.name : undefined} required>
        {(control) => <Input {...control} value={name} maxLength={120} onChange={(event) => setName(event.target.value)} />}
      </Field>
      <Field label={copy.url} hint={tried && wrong.url === copy.urlHint ? undefined : copy.urlHint} error={tried ? wrong.url : undefined} required>
        {(control) => <Input {...control} type="url" inputMode="url" dir="ltr" value={url} placeholder="https://" onChange={(event) => setUrl(event.target.value)} />}
      </Field>
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-brand`}>{copy.brand}</Label>
        <NativeSelect id={`${id}-brand`} value={brandId} onChange={(event) => setBrandId(event.target.value)}>
          {everyBrand ? <NativeSelectOption value="">{copy.allBrands}</NativeSelectOption> : null}
          {active.map((brand) => (
            <NativeSelectOption key={brand.id} value={brand.id}>
              {brand.name}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      <fieldset className="grid gap-2" data-invalid={tried && wrong.events ? true : undefined}>
        <legend className="mb-1 text-sm font-medium">{copy.events}</legend>
        {tried && wrong.events ? (
          <p role="alert" className="text-sm text-destructive">
            {wrong.events}
          </p>
        ) : null}
        {EVENT_NAMES.map((value) => (
          <div key={value} className="flex items-start gap-2">
            <Checkbox id={`${id}-${value}`} checked={events.includes(value)} onCheckedChange={(checked) => setEvents((current) => (checked === true ? [...current, value] : current.filter((entry) => entry !== value)))} />
            <Label htmlFor={`${id}-${value}`} className="text-sm leading-snug font-normal">
              {(copy.eventNames as Record<string, string>)[value] ?? value} <code className="font-mono text-xs text-muted-foreground">{value}</code>
            </Label>
          </div>
        ))}
      </fieldset>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onDone}>
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={create.isPending}>
          {copy.create}
        </Button>
      </DialogFooter>
    </form>
  )
}

function SecretBody({ hook, onClose }: { hook: EventWebhook; onClose: () => void }) {
  const { dict } = useI18n()
  const copy = dict.eventWebhooks
  const [saved, setSaved] = useState(false)
  const id = useId()
  return (
    <>
      <AlertDialogHeader>
        <AlertDialogTitle>{copy.secretTitle}</AlertDialogTitle>
        <AlertDialogDescription>{copy.secretBody}</AlertDialogDescription>
      </AlertDialogHeader>
      <div className="grid min-w-0 gap-3">
        <div className="flex items-start gap-2">
          <code className="min-w-0 flex-1 rounded bg-muted px-2 py-1.5 font-mono text-xs break-all">{hook.secret}</code>
          <CopyButton value={hook.secret} />
        </div>
        <p className="text-xs text-muted-foreground">
          {copy.signatureNote} <code className="font-mono">X-DS-Signature</code>
        </p>
        <div className="flex items-start gap-2">
          <Checkbox id={id} checked={saved} onCheckedChange={(value) => setSaved(value === true)} />
          <Label htmlFor={id} className="text-sm leading-snug font-normal">
            {copy.secretSaved}
          </Label>
        </div>
      </div>
      <AlertDialogFooter>
        <Button type="button" disabled={!saved} onClick={onClose}>
          <X aria-hidden />
          {dict.common.close}
        </Button>
      </AlertDialogFooter>
    </>
  )
}

function HookRow({ hook, onSecret }: { hook: EventWebhook; onSecret: (hook: EventWebhook) => void }) {
  const { dict, t } = useI18n()
  const { workspaceId, brands } = useApp()
  const copy = dict.eventWebhooks
  const queryClient = useQueryClient()
  const [dialog, setDialog] = useState<'delete' | 'rotate' | 'deliveries' | null>(null)
  const brand = brands.find((entry) => entry.id === hook.brand_id)
  const refresh = () => queryClient.invalidateQueries({ queryKey: hooksKey(workspaceId) })
  const onError = (error: unknown) => toast.error(errorMessage(error, dict))
  const ping = useMutation({ mutationFn: () => eventWebhooksApi.ping(workspaceId, hook.id), onSuccess: () => toast.success(copy.pinged), onError })
  const enable = useMutation({
    mutationFn: () => eventWebhooksApi.enable(workspaceId, hook.id),
    onSuccess: async () => {
      toast.success(copy.enabled)
      await refresh()
    },
    onError,
  })
  const rotate = useMutation({
    gcTime: 0,
    onSettled: (): void => rotate.reset(), // the row stays: the new secret is not kept with it
    mutationFn: () => eventWebhooksApi.rotate(workspaceId, hook.id),
    onSuccess: async (result) => {
      setDialog(null)
      onSecret(result)
      await refresh()
    },
    onError,
  })
  const remove = useMutation({
    mutationFn: () => eventWebhooksApi.remove(workspaceId, hook.id),
    onSuccess: async () => {
      setDialog(null)
      toast.success(copy.deleted)
      await refresh()
    },
    onError,
  })
  const state = !hook.active ? 'off' : hook.failing_since ? 'failing' : 'on'
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-3 px-4 py-4 text-sm">
      <div className="min-w-0 flex-1 basis-64 space-y-1">
        <p dir="auto" className="truncate font-medium">{hook.name}</p>
        <p dir="ltr" className="truncate text-start font-mono text-xs text-muted-foreground">{hook.url}</p>
        <p className="text-xs text-muted-foreground">
          {brand ? <bdi>{brand.name}</bdi> : copy.allBrands} · {hook.events.map((name) => (copy.eventNames as Record<string, string>)[name] ?? name).join(', ')}
        </p>
        {!hook.active ? (
          <p className="text-xs text-destructive">{hook.disabled_reason === 'creator_lost_access' ? copy.disabledAccess : copy.disabledFailing}</p>
        ) : hook.failing_since ? (
          <p className="text-xs text-warning-subtle-foreground">
            {t(copy.failingCount, { count: hook.failure_count })} <Time value={hook.failing_since} />
          </p>
        ) : null}
      </div>
      <ToneBadge tone={state === 'on' ? 'success' : state === 'failing' ? 'warning' : 'muted'} status={state === 'failing' ? 'error' : state}>
        {copy.states[state]}
      </ToneBadge>
      <div className="flex items-center gap-1">
        <IconButton label={`${copy.deliveries}: ${hook.name}`} icon={History} onClick={() => setDialog('deliveries')} />
        {hook.active ? (
          <IconButton label={`${copy.ping}: ${hook.name}`} icon={Play} pending={ping.isPending} onClick={() => ping.mutate()} />
        ) : (
          <IconButton label={`${copy.enable}: ${hook.name}`} icon={Power} pending={enable.isPending} onClick={() => enable.mutate()} />
        )}
        <IconButton label={`${copy.rotate}: ${hook.name}`} icon={KeyRound} onClick={() => setDialog('rotate')} />
        <IconButton label={`${copy.delete}: ${hook.name}`} icon={Trash2} destructive onClick={() => setDialog('delete')} />
      </div>
      <ConfirmDialog open={dialog === 'rotate'} onOpenChange={(open) => (open ? undefined : setDialog(null))} title={copy.rotateTitle} description={copy.rotateBody} confirmLabel={copy.rotate} pending={rotate.isPending} onConfirm={() => rotate.mutate()} />
      <ConfirmDialog open={dialog === 'delete'} onOpenChange={(open) => (open ? undefined : setDialog(null))} title={copy.deleteTitle} description={t(copy.deleteBody, { name: hook.name })} confirmLabel={copy.delete} destructive pending={remove.isPending} onConfirm={() => remove.mutate()} />
      <Dialog open={dialog === 'deliveries'} onOpenChange={(open) => (open ? undefined : setDialog(null))}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{copy.deliveries}</DialogTitle>
            <DialogDescription dir="auto">{hook.name}</DialogDescription>
          </DialogHeader>
          {dialog === 'deliveries' ? <Deliveries hook={hook} /> : null}
        </DialogContent>
      </Dialog>
    </li>
  )
}

const DELIVERY_TONE: Record<string, 'success' | 'warning' | 'danger' | 'muted'> = { delivered: 'success', pending: 'warning', failed: 'danger', ignored: 'muted' }

function Deliveries({ hook }: { hook: EventWebhook }) {
  const { dict } = useI18n()
  const { workspaceId } = useApp()
  const copy = dict.eventWebhooks
  const key = [...hooksKey(workspaceId), hook.id, 'deliveries'] as const
  const query = useInfiniteQuery({
    queryKey: key,
    queryFn: ({ pageParam }) => eventWebhooksApi.deliveries(workspaceId, hook.id, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  })
  if (query.isPending) return <LoadingState rows={3} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  const rows = query.data.pages.flatMap((page) => page.data)
  return (
    <div className="space-y-3">
      <Button type="button" variant="outline" size="sm" onClick={() => void query.refetch()} disabled={query.isFetching}>
        <RefreshCw aria-hidden />
        {copy.refresh}
      </Button>
      <RefreshFailed query={query} />
      {rows.length === 0 ? (
        <EmptyState icon={History} title={copy.noDeliveries} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border">
          {rows.map((row) => (
            <DeliveryRow key={row.id} hook={hook} row={row} onSent={() => void query.refetch()} />
          ))}
        </ul>
      )}
      {query.hasNextPage ? (
        <Button type="button" variant="outline" size="sm" disabled={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
          <WaitingText pending={query.isFetchingNextPage} label={dict.common.loading}>{dict.common.loadMore}</WaitingText>
        </Button>
      ) : null}
    </div>
  )
}

function DeliveryRow({ hook, row, onSent }: { hook: EventWebhook; row: EventDelivery; onSent: () => void }) {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const copy = dict.eventWebhooks
  const resend = useMutation({
    mutationFn: () => eventWebhooksApi.redeliver(workspaceId, hook.id, row.id),
    onSuccess: () => {
      toast.success(copy.redelivered)
      onSent()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const eventName = (copy.eventNames as Record<string, string>)[row.event] ?? row.event
  return (
    <li className="space-y-1.5 px-3 py-2.5 text-sm">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium">{eventName}</span>
        <ToneBadge tone={DELIVERY_TONE[row.status] ?? 'muted'} status={row.status === 'delivered' ? 'succeeded' : row.status === 'ignored' ? 'skipped' : row.status}>
          {(copy.statuses as Record<string, string>)[row.status] ?? row.status}
        </ToneBadge>
        <span className="text-xs text-muted-foreground">
          <Time value={row.created_at} />
        </span>
        {hook.active ? <IconButton className="ms-auto" label={`${copy.redeliver}: ${eventName}`} icon={RefreshCw} pending={resend.isPending} onClick={() => resend.mutate()} /> : null}
      </div>
      {row.attempts.length > 0 ? (
        <ul className="space-y-0.5 text-xs text-muted-foreground">
          {row.attempts.map((attempt, index) => (
            <li key={index} className="flex flex-wrap gap-x-2">
              <Time value={attempt.at} />
              <span className={attempt.ok ? undefined : 'text-destructive'}>
                {attempt.ok ? copy.attemptOk : attempt.error === 'http_status' ? t(copy.attemptStatus, { status: attempt.response_status ?? 0 }) : copy.attemptUnreachable}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-xs text-muted-foreground">{copy.noAttempts}</p>
      )}
      <details className="text-xs">
        <summary className="cursor-pointer text-muted-foreground">{copy.payload}</summary>
        <pre dir="ltr" className="mt-1 max-h-48 overflow-auto rounded bg-muted p-2 font-mono">{JSON.stringify(row.payload, null, 2)}</pre>
      </details>
    </li>
  )
}
