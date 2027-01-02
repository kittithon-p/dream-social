'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { BadgeCheck, CircleAlert } from 'lucide-react'
import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { toast } from 'sonner'
import type { z } from 'zod'

import { useApp } from '@/components/app/app-context'
import { LanguagePicker } from '@/components/common/language-picker'
import { Field, FormError } from '@/components/common/field'
import { TimeIn } from '@/components/common/time'
import { TimezoneSelect } from '@/components/common/timezone-select'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api/endpoints'
import { useSetUser } from '@/lib/api/hooks'
import { useUnsaved } from '@/lib/hooks/use-unsaved'
import { loadDictionary } from '@/lib/i18n/load'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { useFollowSaved } from '@/lib/forms/keep-typed'
import { createProfileSchema } from '@/lib/forms/schemas'

import { SettingsCard } from './settings-card'

type FormValues = z.input<ReturnType<typeof createProfileSchema>>

export function ProfileTab() {
  const { dict } = useI18n()
  const { user } = useApp()
  const queryClient = useQueryClient()
  const setUser = useSetUser()
  const [formError, setFormError] = useState<string | null>(null)
  const saved: FormValues = { display_name: user.display_name, locale: user.locale, timezone: user.timezone }
  const form = useForm({ resolver: zodResolver(createProfileSchema(dict)), defaultValues: saved })
  // The tab stays mounted: untouched fields follow a change made elsewhere, typed ones stay.
  const afterSave = useFollowSaved(form, saved)
  const mutation = useMutation({
    mutationFn: ({ values }: { values: Parameters<typeof api.me.update>[0]; typed: FormValues }) => api.me.update(values),
    onSuccess: async ({ user: updated }, { typed }) => {
      const now = { display_name: updated.display_name, locale: updated.locale, timezone: updated.timezone }
      await setUser(now)
      afterSave(typed, now)
      // The notification tab shows this time zone and may still be mounted.
      void queryClient.invalidateQueries({ predicate: (query) => query.queryKey[2] === 'notification-preferences' })
      void loadDictionary(updated.locale).then((next) => toast.success(next.settings.profile.saved))
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['display_name', 'locale', 'timezone'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors, isDirty } = form.formState
  useUnsaved(isDirty, { keptOn: '/settings', ofUser: true })

  return (
    <SettingsCard id="profile-card" title={dict.settings.profile.title} description={dict.settings.profile.description}>
      <form
        method="post"
        noValidate
        className="grid max-w-xl gap-5"
        onSubmit={form.handleSubmit((values) => {
          setFormError(null)
          mutation.mutate({ values, typed: form.getValues() })
        })}
      >
        <FormError message={formError} />
        <div className="grid gap-1.5">
          <p className="text-sm font-medium">{dict.settings.profile.email}</p>
          <p className="flex flex-wrap items-center gap-2 text-sm">
            <bdi>{user.email}</bdi>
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
              <Controller
                control={form.control}
                name="locale"
                render={({ field }) => <LanguagePicker id={props.id} value={field.value} onSelect={field.onChange} />}
              />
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
            <TimeIn text={dict.settings.profile.memberSince} value={user.created_at} style="date" />
          </p>
          <Button type="submit" disabled={!isDirty || mutation.isPending} aria-busy={mutation.isPending}>
            <Waiting pending={mutation.isPending} label={dict.common.saving}>{dict.common.saveChanges}</Waiting>
          </Button>
        </div>
      </form>
    </SettingsCard>
  )
}
