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
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { INTEGRATION_TYPES, integrationsApi, type Integration, type IntegrationType } from '@/lib/api/integrations'
import { validationDetails } from '@/lib/composer/errors'
import { errorMessage } from '@/lib/errors'
import { buildIntegration, fieldsFor, type IntegrationField } from '@/lib/pages/integrations'

export const integrationsKey = (workspaceId: string) => ['workspaces', workspaceId, 'integrations'] as const

/** Create or edit a source. A new webhook secret is handed to `onSecret` and kept nowhere else. */
export function IntegrationForm({ integration, onDone, onSecret }: { integration: Integration | null; onDone: () => void; onSecret: (created: Integration) => void }) {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand } = useApp()
  const queryClient = useQueryClient()
  const copy = dict.integrationsPage
  const [brandId, setBrandId] = useState(integration?.brand_id ?? selectedBrand?.id ?? brands[0]?.id ?? '')
  const [type, setType] = useState<IntegrationType>((integration?.type as IntegrationType) ?? 'ghost')
  const [values, setValues] = useState<Partial<Record<IntegrationField, string>>>({
    name: integration?.name ?? '',
    base_url: integration?.base_url ?? '',
    poll_minutes: typeof integration?.config.poll_minutes === 'number' ? String(integration.config.poll_minutes) : '',
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failure, setFailure] = useState<string | null>(null)

  const save = useMutation({
    // The response may hold a one-time secret: do not keep it in the mutation cache.
    gcTime: 0,
    mutationFn: async () => {
      const { body } = buildIntegration(type, values, integration !== null)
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
      const details = validationDetails(error)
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
      }}
    >
      <FormError message={failure} />
      <Field label={copy.brand} required>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={brandId} disabled={integration !== null} onChange={(event) => setBrandId(event.target.value)}>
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
          hint={integration && field.secret && integration.has_credentials ? copy.keepSecret : undefined}
          error={errors[field.name]}
          required={field.required && !(integration && field.secret)}
        >
          {(control) => (
            <Input
              {...control}
              type={field.secret ? 'password' : field.name === 'poll_minutes' ? 'number' : field.name === 'base_url' ? 'url' : 'text'}
              autoComplete="off"
              spellCheck={false}
              placeholder={field.name === 'base_url' ? (type === 'rss' ? 'https://example.com/feed.xml' : 'https://example.com') : undefined}
              value={values[field.name] ?? ''}
              onChange={(event) => setValues((current) => ({ ...current, [field.name]: event.target.value }))}
            />
          )}
        </Field>
      ))}
      <Button type="submit" disabled={save.isPending || !brandId} aria-busy={save.isPending} className="justify-self-end">
        {save.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {dict.common.save}
      </Button>
    </form>
  )
}
