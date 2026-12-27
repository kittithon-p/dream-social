'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { INTEGRATION_TYPES, integrationsApi, type Integration, type IntegrationType } from '@/lib/api/integrations'
import { useSocialAccounts } from '@/lib/api/content-hooks'
import { validationDetails } from '@/lib/composer/errors'
import { errorMessage } from '@/lib/errors'
import { fieldText } from '@/lib/i18n/field-text'
import { buildIntegration, fieldsFor, sheetConfig, type IntegrationField } from '@/lib/pages/integrations'
import { focusFirstInvalid } from '@/lib/forms/focus-invalid'

export const integrationsKey = (workspaceId: string) => ['workspaces', workspaceId, 'integrations'] as const

/** Create or edit a source. A new webhook secret is handed to `onSecret` and kept nowhere else. */
export function IntegrationForm({ integration, onDone, onSecret }: { integration: Integration | null; onDone: () => void; onSecret: (created: Integration) => void }) {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand, can } = useApp()
  const queryClient = useQueryClient()
  const copy = dict.integrationsPage
  const [brandId, setBrandId] = useState(integration?.brand_id ?? selectedBrand?.id ?? brands[0]?.id ?? '')
  const [type, setType] = useState<IntegrationType>((integration?.type as IntegrationType) ?? 'ghost')
  const [values, setValues] = useState<Partial<Record<IntegrationField, string>>>({
    name: integration?.name ?? '',
    base_url: integration?.base_url ?? '',
    poll_minutes: typeof integration?.config.poll_minutes === 'number' ? String(integration.config.poll_minutes) : '',
    spreadsheet_id: typeof integration?.config.spreadsheet_id === 'string' ? integration.config.spreadsheet_id : '',
    range: typeof integration?.config.range === 'string' ? integration.config.range : '',
  })
  const [accountIds, setAccountIds] = useState<string[]>(() => sheetConfig(integration?.config ?? {}).account_ids ?? [])
  const accounts = useSocialAccounts(workspaceId, brandId || undefined, type === 'google_sheets' && can('social_accounts.read') && Boolean(brandId))
  const stored = () => ({ ...sheetConfig(integration?.config ?? {}), account_ids: accountIds })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failure, setFailure] = useState<string | null>(null)

  const save = useMutation({
    // The response may hold a one-time secret: do not keep it in the mutation cache.
    gcTime: 0,
    mutationFn: async () => {
      const { body } = buildIntegration(type, values, integration !== null, stored())
      const result = integration
        ? await integrationsApi.update(workspaceId, integration.id, body)
        : await integrationsApi.create(workspaceId, { ...body, brand_id: brandId, type })
      if (result.webhook_secret) onSecret(result)
    },
    onSuccess: async () => {
      toast.success(integration ? copy.updated : copy.created)
      await queryClient.invalidateQueries({ queryKey: integrationsKey(workspaceId) })
      onDone()
    },
    onError: (error) => {
      const details = Object.fromEntries(Object.entries(validationDetails(error)).map(([name, message]) => [name, fieldText(message, dict)]))
      setErrors('credentials' in details ? { ...details, [type === 'ghost' ? 'admin_api_key' : 'app_password']: details.credentials ?? '' } : details)
      setFailure(errorMessage(error, dict))
    },
  })

  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        setFailure(null)
        const { missing } = buildIntegration(type, values, integration !== null)
        setErrors(Object.fromEntries(missing.map((name) => [name, dict.validation.required])))
        if (missing.length === 0 && brandId) save.mutate()
        else focusFirstInvalid(event.currentTarget)
      }}
    >
      <FormError message={failure} />
      <Field label={copy.brand} required>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={brandId} disabled={integration !== null} onChange={(event) => {
            setBrandId(event.target.value)
            setAccountIds([])
          }}>
            {brands.map((brand) => (
              <NativeSelectOption key={brand.id} value={brand.id}>
                {brand.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <Field label={copy.type} hint={copy.typeHints[type]} required>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={type} disabled={integration !== null} onChange={(event) => setType(event.target.value as IntegrationType)}>
            {INTEGRATION_TYPES.map((value) => (
              <NativeSelectOption key={value} value={value}>
                {copy.types[value]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      {fieldsFor(type).map((field) => (
        <Field
          key={field.name}
          label={copy.fields[field.name]}
          hint={integration && field.secret && integration.has_credentials ? copy.keepSecret : (copy.fieldHints as Record<string, string>)[field.name]}
          error={errors[field.name]}
          required={field.required && !(integration && field.secret)}
        >
          {(control) =>
            field.multiline ? (
              <span className="grid gap-2">
                <Input
                  type="file"
                  accept="application/json,.json"
                  aria-label={copy.keyFile}
                  onChange={(event) => {
                    const file = event.target.files?.[0]
                    if (file) void file.text().then((value) => setValues((current) => ({ ...current, [field.name]: value })))
                  }}
                />
                <Textarea {...control} rows={4} spellCheck={false} dir="ltr" className="font-mono text-xs" value={values[field.name] ?? ''} onChange={(event) => setValues((current) => ({ ...current, [field.name]: event.target.value }))} />
              </span>
            ) : (
            <Input
              {...control}
              type={field.secret ? 'password' : field.name === 'poll_minutes' ? 'number' : field.name === 'base_url' ? 'url' : 'text'}
              autoComplete="off"
              spellCheck={false}
              placeholder={field.name === 'base_url' ? (type === 'rss' ? 'https://example.com/feed.xml' : 'https://example.com') : undefined}
              value={values[field.name] ?? ''}
              onChange={(event) => setValues((current) => ({ ...current, [field.name]: event.target.value }))}
            />
            )
          }
        </Field>
      ))}
      {type === 'google_sheets' ? (
        <>
          {typeof integration?.config.client_email === 'string' ? (
            <p className="text-sm">
              {copy.shareWith} <code className="font-mono text-xs break-all">{integration.config.client_email}</code>
            </p>
          ) : null}
          <fieldset className="flex flex-wrap gap-3 text-sm">
            <legend className="mb-1 text-sm font-medium">{copy.draftAccounts}</legend>
            {(accounts.data ?? []).map((account) => (
              <label key={account.id} className="flex items-center gap-1.5">
                <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={accountIds.includes(account.id)} onChange={(event) => setAccountIds((current) => (event.target.checked ? [...current, account.id] : current.filter((id) => id !== account.id)))} />
                <bdi>{account.display_name}</bdi>
              </label>
            ))}
            <p className="w-full text-xs text-muted-foreground">{copy.draftAccountsHint}</p>
          </fieldset>
        </>
      ) : null}
      <Button type="submit" disabled={save.isPending || !brandId} aria-busy={save.isPending} className="justify-self-end">
        {save.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {dict.common.save}
      </Button>
    </form>
  )
}
