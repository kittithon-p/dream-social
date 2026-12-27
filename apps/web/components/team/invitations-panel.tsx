'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2, MailPlus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { toast } from 'sonner'

import { roleName } from '@/lib/pages/roles'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Field, FormError } from '@/components/common/field'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useInvitations, useRoles } from '@/lib/api/hooks'
import { api, type InvitationInput } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import type { Invitation } from '@/lib/api/schemas'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createInvitationSchema } from '@/lib/forms/schemas'
import { hasAllPermissions } from '@/lib/permissions'

import { BrandAccessPicker, brandScopeLabel } from './brand-picker'

export function InvitationsPanel() {
  const { dict, t } = useI18n()
  const { workspaceId, brands } = useApp()
  const queryClient = useQueryClient()
  const invitations = useInvitations(workspaceId)
  const roles = useRoles(workspaceId)
  const [inviteOpen, setInviteOpen] = useState(false)
  const [revoking, setRevoking] = useState<Invitation | null>(null)

  const revoke = useMutation({
    mutationFn: (invitation: Invitation) => api.invitations_admin.revoke(workspaceId, invitation.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.invitations(workspaceId) })
      toast.success(dict.team.invitations.revoked)
      setRevoking(null)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  const invitationRole = (invitation: Invitation) => invitation.role_name || roles.data?.find((role) => role.id === invitation.role_id)?.name || '—'

  return (
    <div className="space-y-4">
      <div className="flex justify-end">
        <Button type="button" onClick={() => setInviteOpen(true)}>
          <MailPlus aria-hidden />
          {dict.team.invitations.invite}
        </Button>
      </div>
      {invitations.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(invitations) ? (
        <ErrorState error={invitations.error} onRetry={() => void invitations.refetch()} />
      ) : invitations.data.length === 0 ? (
        <EmptyState icon={MailPlus} title={dict.team.invitations.empty} />
      ) : (
        <div className="overflow-x-auto rounded-lg border border-border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="ps-5">{dict.team.invitations.columns.email}</TableHead>
                <TableHead>{dict.team.invitations.columns.role}</TableHead>
                <TableHead className="hidden md:table-cell">{dict.team.invitations.columns.brands}</TableHead>
                <TableHead className="hidden sm:table-cell">{dict.team.invitations.columns.expires}</TableHead>
                <TableHead className="w-12 pe-5">
                  <span className="sr-only">{dict.common.actions}</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {invitations.data.map((invitation) => (
                <TableRow key={invitation.id}>
                  <TableCell dir="auto" className="ps-5 font-medium max-sm:ps-3 max-sm:break-all max-sm:whitespace-normal">{invitation.email}</TableCell>
                  <TableCell>{roleName({ name: invitationRole(invitation) ?? '' }, dict.roleNames)}</TableCell>
                  <TableCell className="hidden max-w-56 truncate text-muted-foreground md:table-cell">
                    {brandScopeLabel(invitation.all_brands, invitation.brand_ids, brands, dict.common.allBrands)}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground sm:table-cell">
                    <Time value={invitation.expires_at} className="tabular text-sm" />
                  </TableCell>
                  <TableCell className="pe-5 text-end max-sm:pe-2">
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      onClick={() => setRevoking(invitation)}
                      aria-label={`${dict.common.revoke}: ${invitation.email}`}
                    >
                      <Trash2 aria-hidden />
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}

      <Dialog open={inviteOpen} onOpenChange={setInviteOpen}>
        <DialogContent className="sm:max-w-lg">{inviteOpen ? <InviteForm onDone={() => setInviteOpen(false)} /> : null}</DialogContent>
      </Dialog>

      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => (open ? undefined : setRevoking(null))}
        title={t(dict.team.invitations.revokeTitle, { email: revoking?.email ?? '' })}
        description={dict.team.invitations.revokeBody}
        confirmLabel={dict.common.revoke}
        pending={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate(revoking)}
      />
    </div>
  )
}

function InviteForm({ onDone }: { onDone: () => void }) {
  const { dict, t } = useI18n()
  const { workspaceId, brands, access } = useApp()
  const queryClient = useQueryClient()
  const roles = useRoles(workspaceId)
  const [formError, setFormError] = useState<string | null>(null)
  const assignable = (roles.data ?? []).filter((role) => hasAllPermissions(access, role.permissions) && role.key !== 'owner')
  const defaultRole = assignable.find((role) => role.key === 'editor') ?? assignable[0]
  const form = useForm({
    resolver: zodResolver(createInvitationSchema(dict)),
    defaultValues: { email: '', role_id: defaultRole?.id ?? '', all_brands: true, brand_ids: [] as string[] },
  })
  const allBrands = useWatch({ control: form.control, name: 'all_brands' })
  const mutation = useMutation({
    mutationFn: (values: InvitationInput) => api.invitations_admin.create(workspaceId, values),
    onSuccess: async (invitation) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.invitations(workspaceId) })
      toast.success(t(dict.team.invitations.sent, { email: invitation.email }))
      onDone()
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['email', 'role_id', 'all_brands', 'brand_ids'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors } = form.formState

  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        mutation.mutate({ ...values, brand_ids: values.all_brands ? [] : values.brand_ids })
      })}
    >
      <DialogHeader>
        <DialogTitle>{dict.team.invitations.inviteTitle}</DialogTitle>
        <DialogDescription>{dict.team.invitations.inviteBody}</DialogDescription>
      </DialogHeader>
      <FormError message={formError} />
      <Field label={dict.team.invitations.email} error={errors.email?.message} required>
        {(props) => <Input {...props} type="email" autoComplete="off" inputMode="email" {...form.register('email')} />}
      </Field>
      <Field label={dict.team.invitations.role} error={errors.role_id?.message} required>
        {(props) =>
          roles.isPending ? (
            <LoadingState rows={1} />
          ) : unreadable(roles) ? (
            <ErrorState error={roles.error} onRetry={() => void roles.refetch()} compact />
          ) : (
            <NativeSelect {...props} className="w-full" {...form.register('role_id')}>
              {assignable.map((role) => (
                <NativeSelectOption key={role.id} value={role.id}>
                  {roleName(role, dict.roleNames)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )
        }
      </Field>
      <Controller
        control={form.control}
        name="brand_ids"
        render={({ field, fieldState }) => (
          <BrandAccessPicker
            name="invite-brands"
            legend={dict.team.invitations.brandAccess}
            brands={brands}
            allBrands={allBrands}
            brandIds={field.value}
            allLabel={dict.team.invitations.allBrands}
            selectedLabel={dict.team.invitations.selectedBrands}
            error={fieldState.error?.message}
            onChange={(next) => {
              form.setValue('all_brands', next.allBrands)
              field.onChange(next.brandIds)
              if (form.formState.isSubmitted) void form.trigger('brand_ids')
            }}
          />
        )}
      />
      <DialogFooter>
        <Button type="submit" disabled={mutation.isPending || assignable.length === 0} aria-busy={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {mutation.isPending ? dict.auth.sending : dict.team.invitations.send}
        </Button>
      </DialogFooter>
    </form>
  )
}
