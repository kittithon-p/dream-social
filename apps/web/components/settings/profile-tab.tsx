'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { BadgeCheck, CircleAlert, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { Time } from '@/components/common/time'
import { TimezoneSelect } from '@/components/common/timezone-select'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import type { Me } from '@/lib/api/schemas'
import { getDictionary } from '@/lib/i18n'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createProfileSchema } from '@/lib/forms/schemas'

import { SettingsCard } from './settings-card'

export function ProfileTab() {
  const { dict } = useI18n()
  const { user } = useApp()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({
    resolver: zodResolver(createProfileSchema(dict)),
    defaultValues: { display_name: user.display_name, locale: user.locale, timezone: user.timezone },
  })
  const mutation = useMutation({
    mutationFn: api.me.update,
    onSuccess: ({ user: updated }) => {
      queryClient.setQueryData<Me>(queryKeys.me, (previous) => (previous ? { ...previous, user: updated } : previous))
      form.reset({ display_name: updated.display_name, locale: updated.locale, timezone: updated.timezone })
      toast.success(getDictionary(updated.locale).settings.profile.saved)
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['display_name', 'locale', 'timezone'])
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors, isDirty } = form.formState

  return (
    <SettingsCard id="profile-card" title={dict.settings.profile.title} description={dict.settings.profile.description}>
      <form
        noValidate
        className="grid max-w-xl gap-5"
        onSubmit={form.handleSubmit((values) => {
          setFormError(null)
          mutation.mutate(values)
        })}
      >
        <FormError message={formError} />
        <div className="grid gap-1.5">
          <p className="text-sm font-medium">{dict.settings.profile.email}</p>
          <p className="flex flex-wrap items-center gap-2 text-sm">
            {user.email}
            {user.email_verified ? (
              <span className="inline-flex items-center gap-1 text-xs text-success">
                <BadgeCheck className="size-3.5" aria-hidden />
                {dict.settings.profile.emailVerified}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 text-xs text-warning">
                <CircleAlert className="size-3.5" aria-hidden />
                {dict.settings.profile.emailUnverified}
              </span>
            )}
          </p>
        </div>
        <Field label={dict.settings.profile.displayName} error={errors.display_name?.message} required>
          {(props) => <Input {...props} autoComplete="name" {...form.register('display_name')} />}
        </Field>
        <div className="grid gap-5 sm:grid-cols-2">
          <Field label={dict.settings.profile.locale} error={errors.locale?.message} required>
            {(props) => (
              <NativeSelect {...props} className="w-full" {...form.register('locale')}>
                <NativeSelectOption value="th" lang="th">
                  {dict.settings.locales.th}
                </NativeSelectOption>
                <NativeSelectOption value="en" lang="en">
                  {dict.settings.locales.en}
                </NativeSelectOption>
              </NativeSelect>
            )}
          </Field>
          <Field label={dict.settings.profile.timezone} hint={dict.settings.profile.timezoneHint} error={errors.timezone?.message} required>
            {(props) => (
              <Controller
                control={form.control}
                name="timezone"
                render={({ field }) => (
                  <TimezoneSelect {...props} value={field.value} name={field.name} onBlur={field.onBlur} onChange={(event) => field.onChange(event.target.value)} />
                )}
              />
            )}
          </Field>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <p className="text-xs text-muted-foreground">
            {dict.settings.profile.memberSince.split('{date}')[0]}
            <Time value={user.created_at} style="date" />
          </p>
          <Button type="submit" disabled={!isDirty || mutation.isPending} aria-busy={mutation.isPending}>
            {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
            {mutation.isPending ? dict.common.saving : dict.common.saveChanges}
          </Button>
        </div>
      </form>
    </SettingsCard>
  )
}
