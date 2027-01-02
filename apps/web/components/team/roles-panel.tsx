'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Eye, MoreHorizontal, Pencil, Plus, Shield as ShieldIcon, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { toast } from 'sonner'

import { RoleGlyph } from './role-label'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Field, FormError } from '@/components/common/field'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { usePermissionCatalog, useRoles } from '@/lib/api/hooks'
import { roleDescription, roleName } from '@/lib/pages/roles'
import { invitationNote } from '@/lib/pages/team'
import { api, type RoleInput } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { invalidateRoles } from '@/lib/api/team-invalidate'
import { unreadable } from '@/lib/api/query-state'
import type { Role } from '@/lib/api/schemas'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createRoleSchema } from '@/lib/forms/schemas'
import { grantablePermissions } from '@/lib/permissions'

import { PermissionChecklist } from './permission-checklist'

type DialogState = { mode: 'create' } | { mode: 'edit'; role: Role } | { mode: 'view'; role: Role } | null

export function RolesPanel() {
  const { dict, t } = useI18n()
  const { workspaceId, can } = useApp()
  const queryClient = useQueryClient()
  const roles = useRoles(workspaceId)
  const canManage = can('roles.manage')
  const [dialog, setDialog] = useState<DialogState>(null)
  const [deleting, setDeleting] = useState<Role | null>(null)

  const remove = useMutation({
    mutationFn: (role: Role) => api.roles.remove(workspaceId, role.id),
    onSuccess: async (_data, role) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.roles(workspaceId) })
      toast.success(t(dict.team.roles.deleted, { name: role.name }))
      setDeleting(null)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  if (roles.isPending) return <LoadingState rows={4} />
  if (unreadable(roles)) return <ErrorState error={roles.error} onRetry={() => void roles.refetch()} />

  const system = roles.data.filter((role) => role.is_system)
  const custom = roles.data.filter((role) => !role.is_system)

  return (
    <div className="space-y-6">
      {canManage ? (
        <div className="flex justify-end">
          <Button type="button" onClick={() => setDialog({ mode: 'create' })}>
            <Plus aria-hidden />
            {dict.team.roles.create}
          </Button>
        </div>
      ) : null}
      {roles.data.length === 0 ? <EmptyState icon={ShieldIcon} title={dict.team.roles.empty} /> : null}
      {[
        { key: 'custom', title: dict.team.roles.custom, list: custom },
        { key: 'system', title: dict.team.roles.system, list: system },
      ].map((section) =>
        section.list.length === 0 ? null : (
          <section key={section.key} aria-labelledby={`roles-${section.key}`} className="space-y-3">
            <h2 id={`roles-${section.key}`} className="text-sm font-medium text-muted-foreground">
              {section.title}
            </h2>
            <ul className="grid gap-3 md:grid-cols-2">
              {section.list.map((role) => (
                <li key={role.id} className="flex flex-wrap items-start gap-3 rounded-lg border border-border bg-card p-4">
                  <RoleGlyph roleKey={role.key} />
                  <div className="min-w-0 flex-1 basis-40 space-y-1">
                    <p className="flex flex-wrap items-center gap-2 font-medium">
                      {roleName(role, dict.roleNames)}
                      <code className="font-mono text-xs font-normal text-muted-foreground">{role.key}</code>
                    </p>
                    {role.description ? <p className="text-sm text-muted-foreground">{roleDescription(role, dict.systemRoles)}</p> : null}
                    <Badge variant="secondary" className="tabular">
                      {t(dict.team.roles.permissionsCount, { count: role.permissions.length })}
                    </Badge>
                  </div>
                  {role.is_system || !canManage ? (
                    <Button type="button" variant="ghost" size="sm" className="h-auto min-h-8 ms-auto whitespace-normal" onClick={() => setDialog({ mode: 'view', role })}>
                      <Eye aria-hidden />
                      {dict.team.roles.view}
                    </Button>
                  ) : (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button type="button" variant="ghost" size="icon-sm" aria-label={`${dict.common.moreActions}: ${roleName(role, dict.roleNames)}`}>
                          <MoreHorizontal aria-hidden />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setDialog({ mode: 'edit', role })} className="gap-2">
                          <Pencil className="size-4" aria-hidden />
                          {dict.common.edit}
                        </DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => setDeleting(role)} className="gap-2 text-destructive focus:text-destructive">
                          <Trash2 className="size-4" aria-hidden />
                          {dict.common.delete}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </li>
              ))}
            </ul>
          </section>
        ),
      )}

      <Dialog open={dialog !== null} onOpenChange={(open) => (open ? undefined : setDialog(null))}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
          {dialog ? <RoleEditor state={dialog} onDone={() => setDialog(null)} /> : null}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={t(dict.team.roles.deleteTitle, { name: deleting?.name ?? '' })}
        description={dict.team.roles.deleteBody}
        confirmLabel={dict.common.delete}
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting)}
      />
    </div>
  )
}

function RoleEditor({ state, onDone }: { state: NonNullable<DialogState>; onDone: () => void }) {
  const { dict, t } = useI18n()
  const { workspaceId, access } = useApp()
  const queryClient = useQueryClient()
  const catalog = usePermissionCatalog()
  const [formError, setFormError] = useState<string | null>(null)
  const role = state.mode === 'create' ? null : state.role
  const readOnly = state.mode === 'view'
  const formMode = state.mode === 'create' ? 'create' : 'edit'
  const form = useForm({
    resolver: zodResolver(createRoleSchema(dict, formMode)),
    defaultValues: { key: role?.key ?? '', name: role?.name ?? '', description: role ? roleDescription(role, dict.systemRoles) : '', permissions: role?.permissions ?? [] },
  })
  const mutation = useMutation({
    mutationFn: (values: RoleInput) =>
      role ? api.roles.update(workspaceId, role.id, { name: values.name, description: values.description, permissions: values.permissions }) : api.roles.create(workspaceId, values),
    onSuccess: async (saved) => {
      await invalidateRoles(queryClient, workspaceId)
      toast.success(t(role ? dict.team.roles.updated : dict.team.roles.created, { name: saved.name }), invitationNote(saved.cancelled_invitations, dict.team.invitationsCancelled))
      onDone()
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['key', 'name', 'description', 'permissions'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors } = form.formState
  const grantable = grantablePermissions(access, (catalog.data ?? []).map((permission) => permission.key))
  const title =
    state.mode === 'create' ? dict.team.roles.createTitle : state.mode === 'edit' ? t(dict.team.roles.editTitle, { name: state.role.name }) : t(dict.team.roles.viewTitle, { name: roleName(state.role, dict.roleNames) })

  return (
    <form
      method="post"
      noValidate
      className="grid gap-4"
      onSubmit={form.handleSubmit((values) => {
        if (readOnly) return
        setFormError(null)
        mutation.mutate(values)
      })}
    >
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>{role?.is_system ? dict.team.roles.systemReadOnly : role?.description || dict.team.subtitle}</DialogDescription>
      </DialogHeader>
      <FormError message={formError} />
      {readOnly ? null : (
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={dict.team.roles.key} hint={formMode === 'create' ? dict.team.roles.keyHint : undefined} error={errors.key?.message} required={formMode === 'create'}>
            {(props) => (
              <Input {...props} className="font-mono" spellCheck={false} autoCapitalize="none" readOnly={formMode === 'edit'} {...form.register('key')} />
            )}
          </Field>
          <Field label={dict.team.roles.name} error={errors.name?.message} required>
            {(props) => <Input {...props} {...form.register('name')} />}
          </Field>
          <Field label={dict.team.roles.description} error={errors.description?.message} optional className="sm:col-span-2">
            {(props) => <Textarea {...props} rows={2} {...form.register('description')} />}
          </Field>
        </div>
      )}
      <div className="grid gap-2">
        <p className="text-sm font-medium">{dict.team.roles.permissions}</p>
        {catalog.isPending ? (
          <LoadingState rows={4} />
        ) : unreadable(catalog) ? (
          <ErrorState error={catalog.error} onRetry={() => void catalog.refetch()} compact />
        ) : (
          <Controller
            control={form.control}
            name="permissions"
            render={({ field }) => (
              <PermissionChecklist
                idPrefix="role-permission"
                catalog={catalog.data}
                value={field.value}
                onChange={field.onChange}
                readOnly={readOnly}
                selectable={grantable}
                disabledReason={() => dict.team.roles.notGrantable}
              />
            )}
          />
        )}
        {errors.permissions?.message ? <p className="text-sm text-destructive">{errors.permissions.message}</p> : null}
      </div>
      {readOnly ? null : (
        <DialogFooter className="sticky bottom-0 -mx-6 -mb-6 border-t border-border bg-background px-6 py-4">
          <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
            <Waiting pending={mutation.isPending} label={dict.common.saving}>{dict.common.save}</Waiting>
          </Button>
        </DialogFooter>
      )}
    </form>
  )
}
