'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { DateField } from '@/components/ui/date-field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { contentApi, type CampaignInput } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import { CAMPAIGN_STATUSES, type Campaign } from '@/lib/api/content-schemas'
import { validationDetails } from '@/lib/composer/errors'
import { fieldText } from '@/lib/i18n/field-text'
import { errorHeadline } from '@/lib/errors'
import { createCampaignSchema, type CampaignFormValues } from '@/lib/forms/content-schemas'

export function CampaignForm({ campaign, onDone }: { campaign: Campaign | null; onDone: () => void }) {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand } = useApp()
  const queryClient = useQueryClient()
  const schema = useMemo(() => createCampaignSchema(dict), [dict])
  const [failure, setFailure] = useState<string | null>(null)
  const { register, handleSubmit, formState, setError, control: formControl } = useForm<CampaignFormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      brand_id: campaign?.brand_id ?? selectedBrand?.id ?? brands[0]?.id ?? '',
      name: campaign?.name ?? '',
      description: campaign?.description ?? '',
      color: campaign?.color ?? '#354FCC',
      status: campaign?.status ?? 'active',
      starts_on: campaign?.starts_on?.slice(0, 10) ?? '',
      ends_on: campaign?.ends_on?.slice(0, 10) ?? '',
      utm_campaign: campaign?.utm_campaign ?? '',
    },
  })
  const errors = formState.errors
  const brandId = useWatch({ control: formControl, name: 'brand_id' })
  const timeZone = brands.find((brand) => brand.id === brandId)?.timezone

  const save = useMutation({
    mutationFn: (values: CampaignFormValues) => {
      const body: CampaignInput = {
        name: values.name,
        description: values.description,
        color: values.color,
        status: values.status,
        starts_on: values.starts_on || null,
        ends_on: values.ends_on || null,
        utm_campaign: values.utm_campaign || null,
      }
      return campaign ? contentApi.campaigns.update(workspaceId, campaign.id, body) : contentApi.campaigns.create(workspaceId, { ...body, brand_id: values.brand_id })
    },
    onSuccess: async () => {
      toast.success(campaign ? dict.campaigns.updated : dict.campaigns.created)
      await queryClient.invalidateQueries({ queryKey: contentKeys.campaignsRoot(workspaceId) })
      onDone()
    },
    onError: (error) => {
      const details = validationDetails(error)
      for (const [field, message] of Object.entries(details)) setError(field as keyof CampaignFormValues, { message: fieldText(message, dict) })
      setFailure(errorHeadline(error, dict))
    },
  })

  const fields = dict.campaigns.fields
  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={handleSubmit((values) => {
        setFailure(null)
        save.mutate(values)
      })}
    >
      <FormError message={failure} />
      <Field label={fields.brand} error={errors.brand_id?.message} required>
        {(control) => (
          <NativeSelect {...control} {...register('brand_id')} disabled={campaign !== null}>
            {brands.map((brand) => (
              <NativeSelectOption key={brand.id} value={brand.id}>
                {brand.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <Field label={fields.name} error={errors.name?.message} required>
        {(control) => <Input {...control} {...register('name')} />}
      </Field>
      <Field label={fields.description} error={errors.description?.message} optional>
        {(control) => <Textarea {...control} {...register('description')} />}
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={fields.startsOn} error={errors.starts_on?.message} optional>
          {(control) => <Controller control={formControl} name="starts_on" render={({ field }) => <DateField {...control} ref={field.ref} timeZone={timeZone} value={field.value} onChange={field.onChange} />} />}
        </Field>
        <Field label={fields.endsOn} error={errors.ends_on?.message} optional>
          {(control) => <Controller control={formControl} name="ends_on" render={({ field }) => <DateField {...control} ref={field.ref} timeZone={timeZone} value={field.value} onChange={field.onChange} />} />}
        </Field>
        <Field label={fields.status}>
          {(control) => (
            <NativeSelect {...control} {...register('status')}>
              {CAMPAIGN_STATUSES.map((status) => (
                <NativeSelectOption key={status} value={status}>
                  {dict.campaigns.statuses[status]}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Field>
        <Field label={fields.color} error={errors.color?.message}>
          {(control) => <Input type="color" className="h-9 p-1" {...control} {...register('color')} />}
        </Field>
      </div>
      <Field label={fields.utm} hint={fields.utmHint} error={errors.utm_campaign?.message} optional>
        {(control) => <Input className="font-mono" {...control} {...register('utm_campaign')} />}
      </Field>
      <Button type="submit" disabled={save.isPending} aria-busy={save.isPending} className="justify-self-end">
        {save.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {dict.common.save}
      </Button>
    </form>
  )
}
