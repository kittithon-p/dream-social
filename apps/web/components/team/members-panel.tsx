'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { MoreHorizontal, ShieldCheck, ShieldOff, Tags, UserMinus, UserRoundCheck, UserRoundX, Users as UsersIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { RoleLabel } from './role-label'
import { SlowSpinner, Waiting } from '@/components/common/waiting'
import { roleName } from '@/lib/pages/roles'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useMembers, useRoles } from '@/lib/api/hooks'
import { api, type MemberPatch } from '@/lib/api/endpoints'
import { unreadable } from '@/lib/api/query-state'
import { invalidateTeam } from '@/lib/api/team-invalidate'
import type { Member, Role } from '@/lib/api/schemas'
import { errorMessage } from '@/lib/errors'
import { invitationNote } from '@/lib/pages/team'
import { hasAllPermissions } from '@/lib/permissions'

import { BrandAccessPicker, brandScopeLabel } from './brand-picker'

export function MembersPanel() {
  const { dict, t } = useI18n()
  const { workspaceId, can, user, brands, access } = useApp()
  const queryClient = useQueryClient()
  const members = useMembers(workspaceId)
  const canManage = can('members.manage')
  const roles = useRoles(workspaceId, canManage)
  const [removing, setRemoving] = useState<Member | null>(null)
  const [editingBrands, setEditingBrands] = useState<Member | null>(null)

  const update = useMutation({
    mutationFn: ({ member, patch }: { member: Member; patch: MemberPatch }) => api.members.update(workspaceId, member.id, patch),
    onSuccess: async (changed, { member, patch }) => {
      await invalidateTeam(queryClient, workspaceId)
      const name = member.display_name || member.email
      const note = (sentence: string) => invitationNote(changed?.cancelled_invitations, sentence)
      if (patch.status === 'suspended') toast.success(t(dict.team.members.suspendedToast, { name }), note(dict.team.members.suspendedInvitations))
      else if (patch.status === 'active') toast.success(t(dict.team.members.activatedToast, { name }), note(dict.team.invitationsCancelled))
      else toast.success(dict.team.members.updated, note(dict.team.invitationsCancelled))
      setEditingBrands(null)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const remove = useMutation({
    mutationFn: (member: Member) => api.members.remove(workspaceId, member.id),
    onSuccess: async (_data, member) => {
      await invalidateTeam(queryClient, workspaceId)
      toast.success(t(dict.team.members.removed, { name: member.display_name || member.email }))
      setRemoving(null)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  // A caller may only assign roles whose permissions they hold themselves (backend: role_escalation).
  const assignableRoles: Role[] = (roles.data ?? []).filter((role) => hasAllPermissions(access, role.permissions))

  // The roles too: a row says which one its member has, and offers the others.
  if (members.isPending || (canManage && roles.isPending)) return <LoadingState rows={4} />
  if (unreadable(members)) return <ErrorState error={members.error} onRetry={() => void members.refetch()} />
  if (members.data.length === 0) return <EmptyState icon={UsersIcon} title={dict.team.members.empty} />

  return (
    <>
      <div className="overflow-x-auto rounded-lg border border-border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="ps-5">{dict.team.members.columns.member}</TableHead>
              <TableHead>{dict.team.members.columns.role}</TableHead>
              <TableHead className="hidden md:table-cell">{dict.team.members.columns.brands}</TableHead>
              <TableHead className="hidden sm:table-cell">{dict.team.members.columns.twoFactor}</TableHead>
              <TableHead className="hidden lg:table-cell">{dict.team.members.columns.lastLogin}</TableHead>
              {canManage ? (
                <TableHead className="w-12 pe-5">
                  <span className="sr-only">{dict.common.actions}</span>
                </TableHead>
              ) : null}
            </TableRow>
          </TableHeader>
          <TableBody>
            {members.data.map((member) => {
              const isSelf = member.user_id === user.id
              const name = member.display_name || member.email
              const rowPending = update.isPending && update.variables?.member.id === member.id
              return (
                <TableRow key={member.id} className={member.status === 'suspended' ? 'opacity-70' : undefined}>
                  <TableCell className="ps-5 max-sm:max-w-36 max-sm:ps-3">
                    <div className="min-w-0">
                      <p className="flex items-center gap-2 font-medium">
                        <span className="truncate">{name}</span>
                        {isSelf ? <Badge variant="secondary">{dict.common.you}</Badge> : null}
                        {member.status === 'suspended' ? <Badge variant="outline">{dict.common.suspended}</Badge> : null}
                      </p>
                      <p dir="auto" className="truncate text-xs text-muted-foreground">{member.email}</p>
                    </div>
                  </TableCell>
                  <TableCell>
                    {canManage && !isSelf && roles.data ? (
                      <div className="flex items-center gap-2">
                        <NativeSelect
                          size="sm"
                          aria-label={t(dict.team.members.roleFor, { name })}
                          value={member.role_id}
                          disabled={rowPending}
                          onChange={(event) => update.mutate({ member, patch: { role_id: event.target.value } })}
                          className="w-32 sm:w-44"
                        >
                          {assignableRoles.some((role) => role.id === member.role_id) ? null : (
                            <NativeSelectOption value={member.role_id} disabled>
                              <RoleLabel roleKey={member.role_key} name={roleName({ key: member.role_key, name: member.role_name }, dict.roleNames)} />
                            </NativeSelectOption>
                          )}
                          {assignableRoles.map((role) => (
                            <NativeSelectOption key={role.id} value={role.id}>
                              <RoleLabel roleKey={role.key} name={roleName(role, dict.roleNames)} />
                            </NativeSelectOption>
                          ))}
                        </NativeSelect>
                        <SlowSpinner pending={rowPending} label={dict.common.saving} className="size-4 text-muted-foreground" />
                      </div>
                    ) : (
                      <span><RoleLabel roleKey={member.role_key} name={roleName({ key: member.role_key, name: member.role_name }, dict.roleNames)} /></span>
                    )}
                  </TableCell>
                  <TableCell className="hidden max-w-56 truncate text-muted-foreground md:table-cell">
                    {brandScopeLabel(member.all_brands, member.brand_ids, brands, dict.common.allBrands)}
                  </TableCell>
                  <TableCell className="hidden sm:table-cell">
                    {member.totp_enabled ? (
                      <span className="inline-flex items-center gap-1.5 text-sm text-success">
                        <ShieldCheck className="size-4" aria-hidden />
                        {dict.team.members.twoFactorOn}
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1.5 text-sm text-muted-foreground">
                        <ShieldOff className="size-4" aria-hidden />
                        {dict.team.members.twoFactorOff}
                      </span>
                    )}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground lg:table-cell">
                    {member.last_login_at ? <Time value={member.last_login_at} relative className="text-sm" /> : dict.common.never}
                  </TableCell>
                  {canManage ? (
                    <TableCell className="pe-5 text-end max-sm:pe-2">
                      {isSelf ? null : (
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <Button type="button" variant="ghost" size="icon-sm" aria-label={`${dict.common.moreActions}: ${name}`}>
                              <MoreHorizontal aria-hidden />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end" className="w-56">
                            <DropdownMenuItem onSelect={() => setEditingBrands(member)} className="gap-2">
                              <Tags className="size-4" aria-hidden />
                              {dict.team.members.editBrands}
                            </DropdownMenuItem>
                            {member.status === 'active' ? (
                              <DropdownMenuItem onSelect={() => update.mutate({ member, patch: { status: 'suspended' } })} className="gap-2">
                                <UserRoundX className="size-4" aria-hidden />
                                {dict.team.members.suspend}
                              </DropdownMenuItem>
                            ) : (
                              <DropdownMenuItem onSelect={() => update.mutate({ member, patch: { status: 'active' } })} className="gap-2">
                                <UserRoundCheck className="size-4" aria-hidden />
                                {dict.team.members.activate}
                              </DropdownMenuItem>
                            )}
                            <DropdownMenuSeparator />
                            <DropdownMenuItem onSelect={() => setRemoving(member)} className="gap-2 text-destructive focus:text-destructive">
                              <UserMinus className="size-4" aria-hidden />
                              {dict.common.remove}
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      )}
                    </TableCell>
                  ) : null}
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </div>

      <Dialog open={editingBrands !== null} onOpenChange={(open) => (open ? undefined : setEditingBrands(null))}>
        <DialogContent>
          {editingBrands ? (
            <MemberBrandsForm
              member={editingBrands}
              pending={update.isPending}
              onSubmit={(patch) => update.mutate({ member: editingBrands, patch })}
            />
          ) : null}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => (open ? undefined : setRemoving(null))}
        title={t(dict.team.members.removeTitle, { name: removing?.display_name || removing?.email || '' })}
        description={dict.team.members.removeBody}
        confirmLabel={dict.common.remove}
        pending={remove.isPending}
        onConfirm={() => removing && remove.mutate(removing)}
      />
    </>
  )
}

function MemberBrandsForm({ member, pending, onSubmit }: { member: Member; pending: boolean; onSubmit: (patch: MemberPatch) => void }) {
  const { dict, t } = useI18n()
  const { brands } = useApp()
  const [allBrands, setAllBrands] = useState(member.all_brands)
  const [brandIds, setBrandIds] = useState<string[]>(member.brand_ids)
  const [error, setError] = useState<string | undefined>()
  return (
    <form
      method="post"
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (!allBrands && brandIds.length === 0) {
          setError(dict.validation.minOneBrand)
          return
        }
        onSubmit({ all_brands: allBrands, brand_ids: allBrands ? [] : brandIds })
      }}
    >
      <DialogHeader>
        <DialogTitle>{t(dict.team.members.editBrandsTitle, { name: member.display_name || member.email })}</DialogTitle>
        <DialogDescription dir="auto">{member.email}</DialogDescription>
      </DialogHeader>
      <BrandAccessPicker
        name="member-brands"
        legend={dict.team.invitations.brandAccess}
        brands={brands}
        allBrands={allBrands}
        brandIds={brandIds}
        allLabel={dict.team.invitations.allBrands}
        selectedLabel={dict.team.invitations.selectedBrands}
        error={error}
        onChange={(next) => {
          setError(undefined)
          setAllBrands(next.allBrands)
          setBrandIds(next.brandIds)
        }}
      />
      <DialogFooter>
        <Button type="submit" disabled={pending} aria-busy={pending}>
          <Waiting pending={pending} label={dict.common.saving}>{dict.common.save}</Waiting>
        </Button>
      </DialogFooter>
    </form>
  )
}
