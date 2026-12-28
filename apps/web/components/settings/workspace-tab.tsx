'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { toast } from 'sonner'
import type { z } from 'zod'

import { useApp } from '@/components/app/app-context'
import { LanguagePicker } from '@/components/common/language-picker'
import { Field, FormError } from '@/components/common/field'
import { ErrorState, LoadingState } from '@/components/common/states'
import { TimeIn } from '@/components/common/time'
import { TimezoneSelect } from '@/components/common/timezone-select'
import { useI18n } from '@/components/providers/i18n-provider'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import type { Workspace, WorkspaceDetail } from '@/lib/api/schemas'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { resetKeepingTyped } from '@/lib/forms/keep-typed'
import { createWorkspaceSettingsSchema } from '@/lib/forms/schemas'

import { SettingsCard } from './settings-card'

type FormValues = z.input<ReturnType<typeof createWorkspaceSettingsSchema>>

export function WorkspaceTab() {
  const { workspaceQuery } = useApp()
  if (workspaceQuery.isPending) return <LoadingState rows={4} />
  if (unreadable(workspaceQuery)) return <ErrorState error={workspaceQuery.error} onRetry={() => void workspaceQuery.refetch()} />
  return <WorkspaceForm key={workspaceQuery.data.workspace.id} workspace={workspaceQuery.data.workspace} />
}

function WorkspaceForm({ workspace }: { workspace: Workspace }) {
  const { dict } = useI18n()
  const { can, workspaceId } = useApp()
  const queryClient = useQueryClient()
  const canManage = can('workspace.manage')
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({
    resolver: zodResolver(createWorkspaceSettingsSchema(dict)),
    defaultValues: {
      name: workspace.name,
      timezone: workspace.timezone,
      locale: workspace.locale,
      currency: workspace.currency,
    },
    // Untouched fields follow a change made elsewhere, typed ones stay.
    values: { name: workspace.name, timezone: workspace.timezone, locale: workspace.locale, currency: workspace.currency },
    resetOptions: { keepDirtyValues: true },
    disabled: !canManage,
  })
  const mutation = useMutation({
    mutationFn: ({ values }: { values: FormValues; typed: FormValues }) => api.workspaces.update(workspaceId, values),
    onSuccess: async (updated, { typed }) => {
      queryClient.setQueryData<WorkspaceDetail>(queryKeys.workspace(workspaceId), (previous) => (previous ? { ...previous, workspace: updated } : previous))
      resetKeepingTyped(form, typed, { name: updated.name, timezone: updated.timezone, locale: updated.locale, currency: updated.currency })
      await queryClient.invalidateQueries({ queryKey: queryKeys.me })
      toast.success(dict.settings.workspace.saved)
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['name', 'timezone', 'locale', 'currency'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors, isDirty } = form.formState

  return (
    <SettingsCard id="workspace-card" title={dict.settings.workspace.title} description={dict.settings.workspace.description}>
      <div className="grid max-w-xl gap-5">
        {canManage ? null : (
          <Alert>
            <AlertDescription>{dict.settings.workspace.readOnly}</AlertDescription>
          </Alert>
        )}
        <form
          noValidate
          className="grid gap-5"
          onSubmit={form.handleSubmit((values) => {
            setFormError(null)
            mutation.mutate({ values, typed: form.getValues() })
          })}
        >
          <FormError message={formError} />
          <Field label={dict.settings.workspace.name} error={errors.name?.message} required>
            {(props) => <Input {...props} {...form.register('name')} />}
          </Field>
          <dl className="grid gap-4 text-sm sm:grid-cols-2">
            <div className="grid gap-1">
              <dt className="font-medium">{dict.settings.workspace.slug}</dt>
              <dd className="font-mono text-muted-foreground">{workspace.slug}</dd>
            </div>
            <div className="grid gap-1">
              <dt className="font-medium">{dict.settings.workspace.plan}</dt>
              <dd className="font-mono text-muted-foreground">{workspace.plan_code || dict.common.dash}</dd>
            </div>
          </dl>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field label={dict.settings.workspace.timezone} error={errors.timezone?.message} required>
              {(props) => (
                <Controller
                  control={form.control}
                  name="timezone"
                  render={({ field }) => (
                    <TimezoneSelect {...props} value={field.value} name={field.name} disabled={field.disabled} onBlur={field.onBlur} onChange={(event) => field.onChange(event.target.value)} />
                  )}
                />
              )}
            </Field>
            <Field label={dict.settings.workspace.locale} error={errors.locale?.message} required>
              {(props) => (
                <Controller
                  control={form.control}
                  name="locale"
                  render={({ field }) => <LanguagePicker id={props.id} value={field.value} onSelect={field.onChange} />}
                />
              )}
            </Field>
            <Field label={dict.settings.workspace.currency} error={errors.currency?.message} required>
              {(props) => <Input {...props} className="max-w-28 font-mono uppercase" maxLength={3} {...form.register('currency')} />}
            </Field>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs text-muted-foreground">
              <TimeIn text={dict.settings.workspace.createdAt} value={workspace.created_at} style="date" />
            </p>
            {canManage ? (
              <Button type="submit" disabled={!isDirty || mutation.isPending} aria-busy={mutation.isPending}>
                {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
                {mutation.isPending ? dict.common.saving : dict.common.saveChanges}
              </Button>
            ) : null}
          </div>
        </form>
      </div>
    </SettingsCard>
  )
}
