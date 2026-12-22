'use client'

import { Loader2 } from 'lucide-react'
import { useId, useState } from 'react'

import { Field } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

interface Props {
  name: string
  open: boolean
  onOpenChange: (open: boolean) => void
  pending: boolean
  onConfirm: () => void
}

/** Strong confirmation before an account may post publicly: acknowledge and type the account name. */
export function GoLiveDialog({ name, open, onOpenChange, pending, onConfirm }: Props) {
  return (
    <AlertDialog open={open} onOpenChange={(next) => (pending ? undefined : onOpenChange(next))}>
      <AlertDialogContent>{open ? <Body name={name} pending={pending} onConfirm={onConfirm} /> : null}</AlertDialogContent>
    </AlertDialog>
  )
}

function Body({ name, pending, onConfirm }: Pick<Props, 'name' | 'pending' | 'onConfirm'>) {
  const { dict, t } = useI18n()
  const [acknowledged, setAcknowledged] = useState(false)
  const [typed, setTyped] = useState('')
  const ackId = useId()
  const copy = dict.socialAccounts
  const ready = acknowledged && typed.trim() === name.trim()
  return (
    <>
      <AlertDialogHeader>
        <AlertDialogTitle>{t(copy.liveTitle, { name })}</AlertDialogTitle>
        <AlertDialogDescription>{copy.liveBody}</AlertDialogDescription>
      </AlertDialogHeader>
      <div className="flex items-start gap-2">
        <Checkbox id={ackId} checked={acknowledged} onCheckedChange={(value) => setAcknowledged(value === true)} />
        <Label htmlFor={ackId} className="text-sm leading-snug font-normal">
          {copy.liveAck}
        </Label>
      </div>
      <Field label={t(copy.liveTypeName, { name })}>{(control) => <Input {...control} autoComplete="off" value={typed} onChange={(event) => setTyped(event.target.value)} />}</Field>
      <AlertDialogFooter>
        <AlertDialogCancel disabled={pending}>{dict.common.cancel}</AlertDialogCancel>
        <Button type="button" variant="destructive" disabled={!ready || pending} aria-busy={pending} onClick={onConfirm}>
          {pending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {copy.liveConfirm}
        </Button>
      </AlertDialogFooter>
    </>
  )
}
