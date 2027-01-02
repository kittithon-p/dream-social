'use client'

import { Plus, Trash2, Webhook as WebhookIcon } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { IconButton } from '@/components/common/icon-button'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Field, FormError } from '@/components/common/field'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { automationApi, type OutgoingWebhook } from '@/lib/api/automation'
import { unreadable } from '@/lib/api/query-state'
import { automationWebhooksQuery } from '@/lib/api/queries'
import { errorMessage } from '@/lib/errors'
import { useUnsaved } from '@/lib/hooks/use-unsaved'
import { isHttpsUrl } from '@/lib/pages/integrations'

import { SecretDialog } from './secret-dialog'

export function WebhooksPanel() {
  const { dict, t } = useI18n()
  const copy = dict.automationPage
  const { workspaceId, brands, selectedBrand } = useApp()
  const queryClient = useQueryClient()
  const { queryKey: key } = automationWebhooksQuery(workspaceId)
  const query = useQuery(automationWebhooksQuery(workspaceId))
  const asked = useSearchParams().get('brand')
  const [brandId, setBrandId] = useState(brands.find((brand) => brand.id === asked)?.id ?? selectedBrand?.id ?? brands[0]?.id ?? '')
  const [name, setName] = useState('')
  const [url, setUrl] = useState('')
  useUnsaved(Boolean(name.trim() || url.trim()), { keptOn: '/automation' })
  const [invalid, setInvalid] = useState<string | null>(null)
  const [secret, setSecret] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<OutgoingWebhook | null>(null)
  const create = useMutation({
    gcTime: 0,
    mutationFn: async () => {
      const hook = await automationApi.createWebhook(workspaceId, { brand_id: brandId, name: name.trim(), url: url.trim() })
      if (hook.secret) setSecret(hook.secret)
    },
    onSuccess: async () => {
      setName('')
      setUrl('')
      await queryClient.invalidateQueries({ queryKey: key })
    },
  })
  const remove = useMutation({
    mutationFn: (id: string) => automationApi.removeWebhook(workspaceId, id),
    onSuccess: async () => {
      toast.success(copy.webhookDeleted)
      setDeleting(null)
      await queryClient.invalidateQueries({ queryKey: key })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <div className="space-y-5">
      <p className="text-sm text-muted-foreground">{copy.webhooksIntro}</p>
      {brands.length > 0 ? (
        <form
          method="post"
          noValidate
          className="grid gap-3 rounded-lg border border-border bg-card p-4 sm:grid-cols-[10rem_1fr_2fr_auto] sm:items-start"
          onSubmit={(event) => {
            event.preventDefault()
            const problem = !name.trim() ? copy.problems.name : !isHttpsUrl(url) ? copy.problems.https : null
            setInvalid(problem)
            if (!problem) create.mutate()
          }}
        >
          <Field label={copy.brand}>
            {(control) => (
              <NativeSelect {...control} className="w-full" value={brandId} onChange={(event) => setBrandId(event.target.value)}>
                {brands.map((brand) => (
                  <NativeSelectOption key={brand.id} value={brand.id}>
                    {brand.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </Field>
          <Field label={copy.name}>{(control) => <Input {...control} value={name} maxLength={120} onChange={(event) => setName(event.target.value)} />}</Field>
          <Field label={copy.url}>{(control) => <Input {...control} type="url" placeholder="https://example.com/hook" value={url} onChange={(event) => setUrl(event.target.value)} />}</Field>
          <Button type="submit" className="sm:mt-6" disabled={create.isPending}>
            <Plus aria-hidden />
            {copy.addWebhook}
          </Button>
          <div className="sm:col-span-4">
            <FormError message={invalid ?? (create.isError ? errorMessage(create.error, dict) : null)} />
          </div>
        </form>
      ) : null}
      {query.isPending ? (
        <LoadingState rows={2} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data.length === 0 ? (
        <EmptyState icon={WebhookIcon} title={copy.noWebhooks} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {query.data.map((hook) => (
            <li key={hook.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-sm">
              <div className="min-w-0">
                <p dir="auto" className="font-medium">{hook.name}</p>
                <p dir="ltr" className="text-xs break-all text-muted-foreground">{hook.url}</p>
                {hook.failure_count > 0 ? <p className="text-xs text-destructive">{t(copy.failures, { count: hook.failure_count })}</p> : null}
              </div>
              <IconButton label={`${dict.common.delete}: ${hook.name}`} icon={Trash2} destructive onClick={() => setDeleting(hook)} />
            </li>
          ))}
        </ul>
      )}
      <SecretDialog value={secret ? { url: '', secret } : null} onClose={() => setSecret(null)} />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={t(copy.deleteTitle, { name: deleting?.name ?? '' })}
        description={copy.deleteWebhookBody}
        confirmLabel={dict.common.delete}
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
      />
    </div>
  )
}
