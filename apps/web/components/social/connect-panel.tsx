'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useEffect, useMemo } from 'react'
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
import { providerLabel } from '@/lib/composer/capabilities'
import { errorMessage } from '@/lib/errors'
import { createMockAccountSchema, type MockAccountFormValues } from '@/lib/forms/content-schemas'
import { Plug, Wrench } from 'lucide-react'
import { orderForConnecting, splitRelayed } from '@/lib/pages/platform-apps'

import type { useConnectFlow } from './use-connect-flow'


export function ConnectPanel({ capabilities, flow, brandId, onBrand }: { capabilities: CapabilitiesResponse; flow: ReturnType<typeof useConnectFlow>; brandId: string; onBrand: (brandId: string) => void }) {
  const { dict, t } = useI18n()
  const { brands, selectedBrand } = useApp()
  const copy = dict.socialAccounts
  const active = brands.filter((brand) => brand.status === 'active')
  // The channels reached through another service stand apart, so that nobody takes one for a direct connection.
  const { direct, relayed } = splitRelayed(orderForConnecting(Object.keys(capabilities.matrix.platforms)))
  const row = (provider: string) => {
    const ready = flow.ready(provider)
    const platform = providerLabel(provider, dict)
    const app = flow.appOf(provider)
    return (
      <li key={provider} className="flex flex-wrap items-center gap-x-3 gap-y-1.5 py-2">
        <PlatformIcon provider={provider} />
        <div className="min-w-0 flex-1 basis-32">
          <p className="text-sm font-medium">{platform}</p>
          <p className="text-xs text-muted-foreground">
            {flow.needsNoApp(provider) ? dict.platformApps.readyNoApp : ready ? dict.platformApps.ready : flow.canEdit ? dict.platformApps.notSetUp : dict.platformApps.askWho}
          </p>
        </div>
        {ready ? (
          <Button type="button" size="sm" variant="outline" disabled={!brandId || flow.pending} aria-label={t(copy.connect.button, { platform })} onClick={() => flow.start(provider)}>
            <Plug aria-hidden />
            {dict.platformApps.connect}
          </Button>
        ) : null}
        {flow.canEdit && !flow.needsNoApp(provider) ? (
          <Button type="button" size="sm" variant={ready ? 'ghost' : 'default'} aria-label={t(app?.own ? dict.platformApps.keysFor : dict.platformApps.setUpFor, { platform })} onClick={() => flow.setUp(provider)}>
            <Wrench aria-hidden />
            {app?.own ? dict.platformApps.keys : dict.platformApps.setUp}
          </Button>
        ) : null}
        {!flow.known && !ready ? <span className="text-xs text-muted-foreground">{copy.connect.notConfigured}</span> : null}
      </li>
    )
  }

  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <section aria-labelledby="connect-real" className="space-y-3 rounded-lg border border-border bg-card p-5">
        <h2 id="connect-real" className="font-semibold">
          {copy.connect.title}
        </h2>
        <p className="text-sm text-muted-foreground">{copy.connect.body}</p>
        {!selectedBrand && active.length > 1 ? (
          <Field label={dict.platformApps.brandFor}>
            {(control) => (
              <NativeSelect {...control} value={brandId} onChange={(event) => onBrand(event.target.value)}>
                {active.map((brand) => (
                  <NativeSelectOption key={brand.id} value={brand.id}>
                    {brand.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </Field>
        ) : null}
        <ul className="divide-y divide-border">{direct.map(row)}</ul>
        {relayed.length > 0 ? (
          <div className="space-y-1 border-t border-border pt-3">
            <h3 id="connect-relayed" className="text-sm font-semibold">
              {copy.connect.relayTitle}
            </h3>
            <p className="text-sm text-muted-foreground">{copy.connect.relayBody}</p>
            <ul aria-labelledby="connect-relayed" className="divide-y divide-border">
              {relayed.map(row)}
            </ul>
          </div>
        ) : null}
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
