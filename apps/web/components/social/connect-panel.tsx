'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { toast } from 'sonner'

import { PlatformIcon } from '@/components/common/platform-icon'
import { useApp } from '@/components/app/app-context'
import { Field } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { contentApi } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import type { CapabilitiesResponse } from '@/lib/api/content-schemas'
import { canConnectProvider, providerLabel } from '@/lib/composer/capabilities'
import { errorMessage } from '@/lib/errors'
import { createMockAccountSchema, type MockAccountFormValues } from '@/lib/forms/content-schemas'
import { isDirectProvider, isSafeAuthorizeUrl, type DirectProvider } from '@/lib/pages/social'

import { DirectConnectDialog } from './direct-connect-dialog'

export function ConnectPanel({ capabilities }: { capabilities: CapabilitiesResponse }) {
  const { dict, t } = useI18n()
  const { workspaceId, selectedBrand } = useApp()
  const copy = dict.socialAccounts
  const providers = Object.keys(capabilities.matrix.platforms).filter((provider) => provider !== 'mock').sort()

  const [direct, setDirect] = useState<DirectProvider | null>(null)
  const connect = useMutation({
    mutationFn: ({ provider, brandId }: { provider: string; brandId: string }) => contentApi.socialAccounts.connectStart(workspaceId, provider, brandId),
    onSuccess: (result, { provider }) => {
      if (!isSafeAuthorizeUrl(result.authorize_url)) {
        toast.error(dict.states.errorTitle)
        return
      }
      toast.info(t(copy.connect.redirecting, { platform: providerLabel(provider) }))
      window.location.assign(result.authorize_url)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <section aria-labelledby="connect-real" className="space-y-3 rounded-lg border border-border bg-card p-5">
        <h2 id="connect-real" className="font-semibold">
          {copy.connect.title}
        </h2>
        <p className="text-sm text-muted-foreground">{copy.connect.body}</p>
        {!selectedBrand ? <p className="text-sm text-muted-foreground">{copy.connect.brandFirst}</p> : null}
        <ul className="space-y-2">
          {providers.map((provider) => {
            const ready = canConnectProvider(provider, capabilities.registered_providers)
            return (
              <li key={provider} className="flex flex-wrap items-center justify-between gap-2">
                <Button type="button" variant="outline" size="sm" disabled={!ready || !selectedBrand || connect.isPending} onClick={() => {
                  if (!selectedBrand) return
                  if (isDirectProvider(provider)) setDirect(provider)
                  else connect.mutate({ provider, brandId: selectedBrand.id })
                }}>
                  <PlatformIcon provider={provider} />
                  {t(copy.connect.button, { platform: providerLabel(provider) })}
                </Button>
                {!ready ? <span className="text-xs text-muted-foreground">{copy.connect.notConfigured}</span> : null}
              </li>
            )
          })}
        </ul>
        {selectedBrand ? <DirectConnectDialog provider={direct} brandId={selectedBrand.id} onClose={() => setDirect(null)} /> : null}
      </section>
      <section aria-labelledby="connect-mock" className="space-y-3 rounded-lg border border-border bg-card p-5">
        <h2 id="connect-mock" className="font-semibold">
          {copy.mock.title}
        </h2>
        <p className="text-sm text-muted-foreground">{copy.mock.body}</p>
        {capabilities.registered_providers.includes('mock') ? <MockForm /> : <p className="text-sm text-muted-foreground">{copy.mock.disabled}</p>}
      </section>
    </div>
  )
}

function MockForm() {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand } = useApp()
  const queryClient = useQueryClient()
  const schema = useMemo(() => createMockAccountSchema(dict), [dict])
  const copy = dict.socialAccounts.mock
  const { register, handleSubmit, formState, reset, getValues, setValue } = useForm<MockAccountFormValues>({
    resolver: zodResolver(schema),
    defaultValues: { brand_id: selectedBrand?.id ?? brands[0]?.id ?? '', display_name: '', external_account_id: '' },
  })
  // The brands can arrive after this form: the select then shows the first one while the form still holds nothing.
  const firstBrand = selectedBrand?.id ?? brands[0]?.id ?? ''
  useEffect(() => {
    if (!getValues('brand_id') && firstBrand) setValue('brand_id', firstBrand)
  }, [firstBrand, getValues, setValue])
  const create = useMutation({
    mutationFn: (values: MockAccountFormValues) =>
      contentApi.socialAccounts.createMock(workspaceId, {
        brand_id: values.brand_id,
        display_name: values.display_name,
        ...(values.external_account_id ? { external_account_id: values.external_account_id } : {}),
      }),
    onSuccess: async (_result, values) => {
      toast.success(copy.created)
      reset({ brand_id: values.brand_id, display_name: '', external_account_id: '' })
      await queryClient.invalidateQueries({ queryKey: contentKeys.socialAccountsRoot(workspaceId) })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const errors = formState.errors
  return (
    <form noValidate className="grid gap-3" onSubmit={handleSubmit((values) => create.mutate(values))}>
      <Field label={copy.brand} error={errors.brand_id?.message} required>
        {(control) => (
          <NativeSelect {...control} {...register('brand_id')}>
            {brands.map((brand) => (
              <NativeSelectOption key={brand.id} value={brand.id}>
                {brand.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <Field label={copy.name} error={errors.display_name?.message} required>
        {(control) => <Input {...control} {...register('display_name')} />}
      </Field>
      <Field label={copy.externalId} hint={copy.externalIdHint} error={errors.external_account_id?.message} optional>
        {(control) => <Input {...control} {...register('external_account_id')} />}
      </Field>
      <Button type="submit" size="sm" disabled={create.isPending} className="justify-self-start">
        {create.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {copy.create}
      </Button>
    </form>
  )
}
