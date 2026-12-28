'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bot, Check, KeyRound, Loader2, Plus, ServerCog, TriangleAlert, X } from 'lucide-react'
import { useRef, useState } from 'react'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { CopyButton } from '@/components/common/copy-button'
import { Field, FormError } from '@/components/common/field'
import { PlanNotice } from '@/components/billing/plan-notice'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { isApiError } from '@/lib/api/client'
import { useApiKeys, usePermissionCatalog } from '@/lib/api/hooks'
import { api, type ApiKeyInput } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import type { ApiKey, ApiKeyCreated } from '@/lib/api/schemas'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createApiKeySchema, EXPIRY_OPTIONS } from '@/lib/forms/schemas'
import { focusFirstInvalid } from '@/lib/forms/focus-invalid'
import { mcpAddress } from '@/lib/pages/mcp'
import { AI_AGENT_FORBIDDEN_SCOPES, selectableScopes } from '@/lib/permissions'
import { cn } from '@/lib/utils'

import { BrandAccessPicker, brandScopeLabel } from '../team/brand-picker'
import { PermissionChecklist } from '../team/permission-checklist'

function keyState(key: ApiKey, now: number): 'active' | 'revoked' | 'expired' {
  if (key.revoked_at) return 'revoked'
  if (key.expires_at && Date.parse(key.expires_at) <= now) return 'expired'
  return 'active'
}

export function ApiKeysView() {
  const { dict } = useI18n()
  const { can } = useApp()
  const allowed = can('api_keys.manage')
  return (
    <div className="space-y-6">
      <PageHeader title={dict.apiKeys.title} description={dict.apiKeys.subtitle} />
      <PlanNotice feature="api_access" />
      <McpCard />
      {allowed ? <ApiKeysSection /> : <ForbiddenState permission="api_keys.manage" />}
    </div>
  )
}

function McpCard() {
  const { dict } = useI18n()
  return (
    <section aria-labelledby="mcp-title" className="grid gap-4 rounded-lg border border-border bg-card p-5 sm:grid-cols-[auto_minmax(0,1fr)]">
      <span className="flex size-10 items-center justify-center rounded-md bg-accent text-accent-foreground" aria-hidden>
        <ServerCog className="size-5" />
      </span>
      <div className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <h2 id="mcp-title" className="font-semibold">
            {dict.apiKeys.mcpTitle}
          </h2>
        </div>
        <p className="text-sm text-muted-foreground">{dict.apiKeys.mcpBody}</p>
        <ul className="grid gap-1 text-sm text-muted-foreground sm:grid-cols-3">
          {dict.apiKeys.mcpPoints.map((point) => (
            <li key={point} className="flex gap-2">
              <span className="mt-2.5 size-1.5 shrink-0 rounded-full bg-primary/70" aria-hidden />
              {point}
            </li>
          ))}
        </ul>
        <McpConnect />
      </div>
    </section>
  )
}

/** How to connect an assistant, shown only where the MCP server answers at this address. */
function McpConnect() {
  const { dict } = useI18n()
  const address = useQuery({
    queryKey: ['mcp-address'],
    queryFn: async () => {
      const response = await fetch('/.well-known/oauth-protected-resource/mcp', { headers: { accept: 'application/json' } })
      return response.ok ? mcpAddress(await response.json().catch(() => null)) : null
    },
    retry: false,
  })
  if (!address.data) return null
  return (
    <div className="space-y-2 rounded-md border border-border p-3">
      <p className="text-sm font-medium">{dict.apiKeys.mcpAddress}</p>
      <div className="flex flex-wrap items-center gap-2">
        <code dir="ltr" className="min-w-0 font-mono text-xs break-all">{address.data}</code>
        <CopyButton value={address.data} />
      </div>
      <ol className="list-decimal space-y-1 ps-5 text-sm text-muted-foreground">
        <li>{dict.apiKeys.mcpStepAdd}</li>
        <li>{dict.apiKeys.mcpStepAllow}</li>
      </ol>
    </div>
  )
}

function ApiKeysSection() {
  const { dict, t } = useI18n()
  const { workspaceId, brands } = useApp()
  const queryClient = useQueryClient()
  const keys = useApiKeys(workspaceId)
  const [createOpen, setCreateOpen] = useState(false)
  const [created, setCreated] = useState<ApiKeyCreated | null>(null)
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [showRevoked, setShowRevoked] = useState(false)
  const [now] = useState(() => Date.now())

  const revoke = useMutation({
    mutationFn: (key: ApiKey) => api.apiKeys.revoke(workspaceId, key.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.apiKeys(workspaceId) })
      toast.success(dict.apiKeys.revoked)
      setRevoking(null)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  const list = keys.data ?? []
  const inactiveCount = list.filter((key) => keyState(key, now) !== 'active').length
  const visible = showRevoked ? list : list.filter((key) => keyState(key, now) === 'active')

  const createButton = (
    <Button type="button" onClick={() => setCreateOpen(true)}>
      <Plus aria-hidden />
      {dict.apiKeys.create}
    </Button>
  )

  return (
    <section aria-label={dict.apiKeys.title} className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        {inactiveCount > 0 ? (
          <div className="flex items-center gap-2">
            <Switch id="show-revoked" checked={showRevoked} onCheckedChange={setShowRevoked} />
            <Label htmlFor="show-revoked" className="text-sm font-normal">
              {dict.apiKeys.showRevoked} <span className="tabular text-muted-foreground">({inactiveCount})</span>
            </Label>
          </div>
        ) : (
          <span />
        )}
        {createButton}
      </div>
      {keys.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(keys) ? (
        <ErrorState error={keys.error} onRetry={() => void keys.refetch()} />
      ) : visible.length === 0 ? (
        <EmptyState icon={KeyRound} title={dict.apiKeys.emptyTitle} description={dict.apiKeys.emptyBody} />
      ) : (
        <div className="overflow-x-auto rounded-lg border border-border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="ps-5">{dict.apiKeys.columns.name}</TableHead>
                <TableHead>{dict.apiKeys.columns.prefix}</TableHead>
                <TableHead className="hidden md:table-cell">{dict.apiKeys.columns.scopes}</TableHead>
                <TableHead className="hidden lg:table-cell">{dict.apiKeys.columns.brands}</TableHead>
                <TableHead className="hidden sm:table-cell">{dict.apiKeys.columns.expires}</TableHead>
                <TableHead className="hidden lg:table-cell">{dict.apiKeys.columns.lastUsed}</TableHead>
                <TableHead className="w-24 pe-5">
                  <span className="sr-only">{dict.common.actions}</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {visible.map((key) => {
                const state = keyState(key, now)
                return (
                  <TableRow key={key.id} className={state === 'active' ? undefined : 'text-muted-foreground'}>
                    <TableCell className="ps-5 max-sm:ps-3 max-sm:whitespace-normal">
                      <p className="flex flex-wrap items-center gap-2 font-medium">
                        {key.name}
                        {key.is_ai_agent ? (
                          <Badge variant="secondary" className="gap-1">
                            <Bot aria-hidden />
                            {dict.apiKeys.aiBadge}
                          </Badge>
                        ) : null}
                        {state === 'revoked' ? <Badge variant="outline">{dict.common.revoked}</Badge> : null}
                        {state === 'expired' ? <Badge variant="outline">{dict.common.expired}</Badge> : null}
                      </p>
                    </TableCell>
                    <TableCell>
                      <code className="font-mono text-xs">{key.prefix}…</code>
                    </TableCell>
                    <TableCell className="hidden md:table-cell">
                      <span title={key.scopes.join(', ')} className="tabular text-sm">
                        {t(dict.apiKeys.scopesCount, { count: key.scopes.length })}
                      </span>
                    </TableCell>
                    <TableCell className="hidden max-w-48 truncate text-sm lg:table-cell">
                      {brandScopeLabel(false, key.brand_ids, brands, dict.common.allBrands)}
                    </TableCell>
                    <TableCell className="hidden text-sm sm:table-cell">
                      {key.expires_at ? <Time value={key.expires_at} style="date" className="tabular" /> : dict.common.noExpiry}
                    </TableCell>
                    <TableCell className="hidden text-sm lg:table-cell">
                      {key.last_used_at ? <Time value={key.last_used_at} relative /> : dict.common.never}
                    </TableCell>
                    <TableCell className="pe-5 text-end max-sm:pe-2">
                      {state === 'revoked' ? null : (
                        <Button type="button" variant="ghost" size="sm" className="text-destructive hover:text-destructive" onClick={() => setRevoking(key)}>
                          {dict.common.revoke}
                          <span className="sr-only">: {key.name}</span>
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
          {createOpen ? (
            <CreateKeyForm
              onCreated={(result) => {
                setCreateOpen(false)
                setCreated(result)
              }}
              onClose={() => setCreateOpen(false)}
            />
          ) : null}
        </DialogContent>
      </Dialog>

      <TokenDialog created={created} onClose={() => setCreated(null)} />

      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => (open ? undefined : setRevoking(null))}
        title={t(dict.apiKeys.revokeTitle, { name: revoking?.name ?? '' })}
        description={dict.apiKeys.revokeBody}
        confirmLabel={dict.common.revoke}
        pending={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate(revoking)}
      />
    </section>
  )
}

function CreateKeyForm({ onCreated, onClose }: { onCreated: (result: ApiKeyCreated) => void; onClose: () => void }) {
  const { dict, t } = useI18n()
  const { workspaceId, brands, access } = useApp()
  const queryClient = useQueryClient()
  const catalog = usePermissionCatalog()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({
    resolver: zodResolver(createApiKeySchema(dict)),
    defaultValues: { name: '', scopes: [] as string[], is_ai_agent: false, all_brands: true, brand_ids: [] as string[], expires: '90' as (typeof EXPIRY_OPTIONS)[number] },
    shouldFocusError: false,
  })
  const formRef = useRef<HTMLFormElement>(null)
  const isAiAgent = useWatch({ control: form.control, name: 'is_ai_agent' })
  const allBrands = useWatch({ control: form.control, name: 'all_brands' })
  const selectable = selectableScopes(access, (catalog.data ?? []).map((permission) => permission.key), isAiAgent)

  const mutation = useMutation({
    mutationFn: (body: ApiKeyInput) => api.apiKeys.create(workspaceId, body),
    gcTime: 0,
    onSuccess: async (result) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.apiKeys(workspaceId) })
      toast.success(t(dict.apiKeys.created, { name: result.api_key.name }))
      onCreated(result)
    },
    onError: async (error) => {
      if (isApiError(error) && error.code === 'idempotency_secret_not_replayable') {
        await queryClient.invalidateQueries({ queryKey: queryKeys.apiKeys(workspaceId) })
        toast.warning(errorMessage(error, dict))
        onClose()
        return
      }
      const { applied } = applyFieldErrors(error, form.setError, ['name', 'scopes', 'brand_ids'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
      if (applied) focusFirstInvalid(formRef.current)
    },
  })
  const { errors } = form.formState

  return (
    <form
      ref={formRef}
      noValidate
      className="grid gap-5"
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        const scopes = values.is_ai_agent ? values.scopes.filter((scope) => !AI_AGENT_FORBIDDEN_SCOPES.includes(scope)) : values.scopes
        const body: ApiKeyInput = { name: values.name, scopes, is_ai_agent: values.is_ai_agent }
        if (!values.all_brands) body.brand_ids = values.brand_ids
        if (values.expires !== 'never') body.expires_in_days = Number(values.expires)
        mutation.mutate(body)
      }, (_, event) => focusFirstInvalid(event?.target))}
    >
      <DialogHeader>
        <DialogTitle>{dict.apiKeys.createTitle}</DialogTitle>
        <DialogDescription>{dict.apiKeys.createBody}</DialogDescription>
      </DialogHeader>
      <FormError message={formError} />
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_12rem]">
        <Field label={dict.apiKeys.name} hint={dict.apiKeys.nameHint} error={errors.name?.message} required>
          {(props) => <Input {...props} autoComplete="off" {...form.register('name')} />}
        </Field>
        <Field label={dict.apiKeys.expires}>
          {(props) => (
            <NativeSelect {...props} className="w-full" {...form.register('expires')}>
              {EXPIRY_OPTIONS.map((option) => (
                <NativeSelectOption key={option} value={option}>
                  {option === 'never' ? dict.apiKeys.expiresOptions.never : dict.apiKeys.expiresOptions[`d${option}` as 'd30' | 'd90' | 'd180' | 'd365']}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Field>
      </div>

      <Controller
        control={form.control}
        name="is_ai_agent"
        render={({ field }) => (
          <div className={cn('flex items-start justify-between gap-4 rounded-md border px-4 py-3', field.value ? 'border-primary bg-accent' : 'border-border')}>
            <div className="space-y-0.5">
              <label htmlFor="api-key-ai" className="flex items-center gap-2 text-sm font-medium">
                <Bot className="size-4" aria-hidden />
                {dict.apiKeys.aiAgent}
              </label>
              <p id="api-key-ai-hint" className="text-xs text-muted-foreground">
                {dict.apiKeys.aiAgentHint}
              </p>
            </div>
            <Switch
              id="api-key-ai"
              checked={field.value}
              aria-describedby="api-key-ai-hint"
              onCheckedChange={(checked) => {
                field.onChange(checked)
                if (checked) {
                  form.setValue(
                    'scopes',
                    form.getValues('scopes').filter((scope) => !AI_AGENT_FORBIDDEN_SCOPES.includes(scope)),
                  )
                }
              }}
            />
          </div>
        )}
      />

      <div className="grid gap-2" data-invalid={errors.scopes ? true : undefined}>
        <p className="text-sm font-medium">
          {dict.apiKeys.scopes}
          <span className="text-destructive" aria-hidden>
            *
          </span>
        </p>
        {errors.scopes?.message ? (
          <p role="alert" className="text-sm text-destructive">
            {errors.scopes.message}
          </p>
        ) : null}
        {catalog.isPending ? (
          <LoadingState rows={3} />
        ) : unreadable(catalog) ? (
          <ErrorState error={catalog.error} onRetry={() => void catalog.refetch()} compact />
        ) : (
          <Controller
            control={form.control}
            name="scopes"
            render={({ field }) => (
              <PermissionChecklist
                idPrefix="api-scope"
                catalog={catalog.data}
                value={field.value}
                onChange={field.onChange}
                selectable={selectable}
                disabledReason={(key) =>
                  isAiAgent && AI_AGENT_FORBIDDEN_SCOPES.includes(key) ? dict.apiKeys.aiForbidden : dict.team.roles.notGrantable
                }
              />
            )}
          />
        )}
      </div>

      <Controller
        control={form.control}
        name="brand_ids"
        render={({ field, fieldState }) => (
          <BrandAccessPicker
            name="api-key-brands"
            legend={dict.apiKeys.brandAccess}
            brands={brands}
            allBrands={allBrands}
            brandIds={field.value}
            allLabel={dict.apiKeys.allBrands}
            selectedLabel={dict.apiKeys.selectedBrands}
            error={fieldState.error?.message}
            onChange={(next) => {
              form.setValue('all_brands', next.allBrands)
              field.onChange(next.brandIds)
              if (form.formState.isSubmitted) void form.trigger('brand_ids')
            }}
          />
        )}
      />

      <DialogFooter className="sticky bottom-0 -mx-6 -mb-6 border-t border-border bg-background px-6 py-4">
        <Button type="button" variant="outline" onClick={onClose} disabled={mutation.isPending}>
          <X aria-hidden />
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {mutation.isPending ? dict.common.creating : dict.apiKeys.create}
        </Button>
      </DialogFooter>
    </form>
  )
}

/** Shows the secret once. Closing requires an explicit acknowledgement so the token is not lost by accident. */
function TokenDialog({ created, onClose }: { created: ApiKeyCreated | null; onClose: () => void }) {
  const { dict } = useI18n()
  const [acknowledged, setAcknowledged] = useState(false)
  const close = () => {
    setAcknowledged(false)
    onClose()
  }
  return (
    <Dialog open={created !== null} onOpenChange={(open) => (open || !acknowledged ? undefined : close())}>
      <DialogContent showCloseButton={false} onEscapeKeyDown={(event) => (acknowledged ? undefined : event.preventDefault())} onInteractOutside={(event) => event.preventDefault()}>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <TriangleAlert className="size-5 text-warning" aria-hidden />
            {dict.apiKeys.tokenTitle}
          </DialogTitle>
          <DialogDescription>{dict.apiKeys.tokenBody}</DialogDescription>
        </DialogHeader>
        {created ? (
          <div className="grid gap-2">
            <Label htmlFor="api-token">{dict.apiKeys.tokenLabel}</Label>
            <div className="flex gap-2">
              <Input id="api-token" readOnly value={created.token} className="font-mono text-xs" onFocus={(event) => event.currentTarget.select()} />
              <CopyButton value={created.token} />
            </div>
            <p dir="auto" className="text-xs text-muted-foreground">{created.api_key.name}</p>
          </div>
        ) : null}
        <div className="flex items-center gap-2">
          <Checkbox id="token-ack" checked={acknowledged} onCheckedChange={(value) => setAcknowledged(value === true)} />
          <Label htmlFor="token-ack" className="text-sm font-normal">
            {dict.apiKeys.tokenAck}
          </Label>
        </div>
        <DialogFooter>
          <Button type="button" onClick={close} disabled={!acknowledged}>
            <Check aria-hidden />
            {dict.apiKeys.done}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
