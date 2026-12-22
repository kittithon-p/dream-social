'use client'

import { Loader2 } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { Field } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import type { PauseInput } from '@/lib/api/content-endpoints'
import { CONTENT_KINDS, type ContentKind, type SocialAccount } from '@/lib/api/content-schemas'
import { createPauseSchema } from '@/lib/forms/content-schemas'

interface PauseDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  accounts: SocialAccount[]
  pending: boolean
  onSubmit: (input: PauseInput) => void
}

export function PauseDialog(props: PauseDialogProps) {
  const { dict } = useI18n()
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{dict.queuePage.pauseTitle}</DialogTitle>
          <DialogDescription>{dict.queuePage.pauseDescription}</DialogDescription>
          <p className="text-sm text-muted-foreground">{dict.queuePage.overdueNote}</p>
        </DialogHeader>
        {props.open ? <PauseForm {...props} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function PauseForm({ accounts, pending, onSubmit }: PauseDialogProps) {
  const { dict } = useI18n()
  const { brands, selectedBrand, access } = useApp()
  const allBrands = access?.all_brands === true
  const [scope, setScope] = useState<'brand' | 'account' | 'content_kind'>('brand')
  const [brandId, setBrandId] = useState(selectedBrand?.id ?? brands[0]?.id ?? '')
  const [accountId, setAccountId] = useState('')
  const [kind, setKind] = useState<ContentKind>(CONTENT_KINDS[0])
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState<{ reason?: string; target?: string }>({})

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    const parsed = createPauseSchema(dict).safeParse({ scope, brand_id: brandId, social_account_id: accountId, content_kind: kind, reason })
    const missingTarget = (scope === 'brand' && !brandId) || (scope === 'account' && !accountId) || (scope === 'content_kind' && !brandId && !allBrands)
    if (!parsed.success || missingTarget) {
      setErrors({
        reason: parsed.success ? undefined : parsed.error.issues.find((issue) => issue.path[0] === 'reason')?.message,
        target: missingTarget ? dict.validation.required : undefined,
      })
      return
    }
    const text = parsed.data.reason
    if (scope === 'account') onSubmit({ social_account_id: accountId, reason: text })
    else if (scope === 'brand') onSubmit({ brand_id: brandId, reason: text })
    else onSubmit({ content_kind: kind, ...(brandId ? { brand_id: brandId } : {}), reason: text })
  }

  const kinds = dict.contentKinds as Record<string, string>
  return (
    <form onSubmit={submit} noValidate className="grid gap-4">
      <Field label={dict.queuePage.scope}>
        {(control) => (
          <NativeSelect {...control} value={scope} onChange={(event) => setScope(event.target.value as typeof scope)}>
            {(['brand', 'account', 'content_kind'] as const).map((value) => (
              <NativeSelectOption key={value} value={value}>
                {dict.queuePage.scopes[value]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      {scope === 'account' ? (
        <Field label={dict.queuePage.scopes.account} error={errors.target} required>
          {(control) => (
            <NativeSelect {...control} value={accountId} onChange={(event) => setAccountId(event.target.value)}>
              <NativeSelectOption value="">—</NativeSelectOption>
              {accounts.map((account) => (
                <NativeSelectOption key={account.id} value={account.id}>
                  {account.display_name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Field>
      ) : (
        <Field label={dict.queuePage.scopes.brand} error={errors.target} required={scope === 'brand'}>
          {(control) => (
            <NativeSelect {...control} value={brandId} onChange={(event) => setBrandId(event.target.value)}>
              {scope === 'content_kind' && allBrands ? <NativeSelectOption value="">{dict.queuePage.pauseScope.workspace}</NativeSelectOption> : null}
              {brands.map((brand) => (
                <NativeSelectOption key={brand.id} value={brand.id}>
                  {brand.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Field>
      )}
      {scope === 'content_kind' ? (
        <Field label={dict.queuePage.scopes.content_kind}>
          {(control) => (
            <NativeSelect {...control} value={kind} onChange={(event) => setKind(event.target.value as ContentKind)}>
              {CONTENT_KINDS.map((value) => (
                <NativeSelectOption key={value} value={value}>
                  {kinds[value] ?? value}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Field>
      ) : null}
      <Field label={dict.queuePage.reason} error={errors.reason} required>
        {(control) => <Textarea {...control} value={reason} maxLength={500} onChange={(event) => setReason(event.target.value)} />}
      </Field>
      <DialogFooter>
        <Button type="submit" disabled={pending} aria-busy={pending}>
          {pending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {dict.queuePage.pauseConfirm}
        </Button>
      </DialogFooter>
    </form>
  )
}

export function EmergencyDialog({ open, onOpenChange, pending, onConfirm }: { open: boolean; onOpenChange: (open: boolean) => void; pending: boolean; onConfirm: (reason: string) => void }) {
  return (
    <AlertDialog open={open} onOpenChange={(next) => (pending ? undefined : onOpenChange(next))}>
      <AlertDialogContent>{open ? <EmergencyBody pending={pending} onConfirm={onConfirm} /> : null}</AlertDialogContent>
    </AlertDialog>
  )
}

function EmergencyBody({ pending, onConfirm }: { pending: boolean; onConfirm: (reason: string) => void }) {
  const { dict } = useI18n()
  const [reason, setReason] = useState('')
  return (
    <>
      <AlertDialogHeader>
        <AlertDialogTitle>{dict.queuePage.emergencyTitle}</AlertDialogTitle>
        <AlertDialogDescription>{dict.queuePage.emergencyBody}</AlertDialogDescription>
      </AlertDialogHeader>
      <Field label={dict.queuePage.emergencyReason} required>
        {(control) => <Textarea {...control} value={reason} maxLength={500} onChange={(event) => setReason(event.target.value)} />}
      </Field>
      <AlertDialogFooter>
        <AlertDialogCancel disabled={pending}>{dict.common.cancel}</AlertDialogCancel>
        <Button type="button" variant="destructive" disabled={pending || reason.trim() === ''} onClick={() => onConfirm(reason.trim())}>
          {pending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {dict.queuePage.emergencyConfirm}
        </Button>
      </AlertDialogFooter>
    </>
  )
}
