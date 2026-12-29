'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { toast } from 'sonner'

import { Field, FormError } from '@/components/common/field'
import { TimezoneSelect } from '@/components/common/timezone-select'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { DEFAULT_TIMEZONE } from '@/lib/datetime'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createWorkspaceSchema } from '@/lib/forms/schemas'

import { useApp } from './app-context'

export function CreateWorkspaceDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { setWorkspace } = useApp()
  // Closed first: the page below may hold something unsaved, and the question about it needs the screen.
  const created = (id: string) => {
    onOpenChange(false)
    setWorkspace(id)
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>{open ? <CreateWorkspaceForm onCreated={created} /> : null}</DialogContent>
    </Dialog>
  )
}

export function CreateWorkspaceForm({ onCreated, inDialog = true }: { onCreated: (id: string) => void; inDialog?: boolean }) {
  const { dict, t } = useI18n()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({
    resolver: zodResolver(createWorkspaceSchema(dict)),
    defaultValues: { name: '', slug: '', timezone: DEFAULT_TIMEZONE },
  })
  const mutation = useMutation({
    mutationFn: (values: { name: string; slug: string; timezone: string }) =>
      api.workspaces.create({ name: values.name, slug: values.slug || undefined, timezone: values.timezone }),
    onSuccess: async (workspace) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.me })
      toast.success(t(dict.workspaceForm.created, { name: workspace.name }))
      onCreated(workspace.id)
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['name', 'slug', 'timezone'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors } = form.formState

  return (
    <form
      noValidate
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        mutation.mutate(values)
      })}
      className="grid gap-4"
    >
      {/* A dialog title throws outside a dialog, and the page without a workspace shows this form on its own. */}
      {inDialog ? (
        <DialogHeader>
          <DialogTitle>{dict.workspaceForm.title}</DialogTitle>
          <DialogDescription>{dict.workspaceForm.description}</DialogDescription>
        </DialogHeader>
      ) : (
        <div className="space-y-2">
          <h2 className="text-lg font-semibold">{dict.workspaceForm.title}</h2>
          <p className="text-sm text-muted-foreground">{dict.workspaceForm.description}</p>
        </div>
      )}
      <FormError message={formError} />
      <Field label={dict.workspaceForm.name} error={errors.name?.message} required>
        {(props) => <Input {...props} autoComplete="organization" {...form.register('name')} />}
      </Field>
      <Field label={dict.workspaceForm.slug} hint={dict.workspaceForm.slugHint} error={errors.slug?.message} optional>
        {(props) => <Input {...props} className="font-mono" spellCheck={false} autoCapitalize="none" {...form.register('slug')} />}
      </Field>
      <Field label={dict.workspaceForm.timezone} error={errors.timezone?.message} required>
        {(props) => (
          <Controller
            control={form.control}
            name="timezone"
            render={({ field }) => <TimezoneSelect {...props} value={field.value} onChange={(event) => field.onChange(event.target.value)} onBlur={field.onBlur} name={field.name} />}
          />
        )}
      </Field>
      <DialogFooter>
        <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {mutation.isPending ? dict.common.creating : dict.common.create}
        </Button>
      </DialogFooter>
    </form>
  )
}
