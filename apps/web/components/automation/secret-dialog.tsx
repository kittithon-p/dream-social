'use client'

import { X } from 'lucide-react'
import { useId, useState } from 'react'

import { CopyButton } from '@/components/common/copy-button'
import { useI18n } from '@/components/providers/i18n-provider'
import { AlertDialog, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'

export interface OneTimeSecret {
  /** Incoming webhook path on this site; empty for outgoing webhooks. */
  url: string
  secret: string
}

/** A signing secret shown exactly once; closing requires saying it was stored. */
export function SecretDialog({ value, onClose }: { value: OneTimeSecret | null; onClose: () => void }) {
  return (
    <AlertDialog open={value !== null}>
      <AlertDialogContent>{value ? <Body key={value.secret} value={value} onClose={onClose} /> : null}</AlertDialogContent>
    </AlertDialog>
  )
}

function Body({ value, onClose }: { value: OneTimeSecret; onClose: () => void }) {
  const { dict } = useI18n()
  const copy = dict.integrationsPage.secret
  const [saved, setSaved] = useState(false)
  const id = useId()
  const row = (label: string, text: string) => (
    <div className="grid gap-1">
      <span className="text-xs font-medium text-muted-foreground">{label}</span>
      <div className="flex items-start gap-2">
        <code className="min-w-0 flex-1 rounded bg-muted px-2 py-1.5 font-mono text-xs break-all">{text}</code>
        <CopyButton value={text} />
      </div>
    </div>
  )
  return (
    <>
      <AlertDialogHeader>
        <AlertDialogTitle>{copy.title}</AlertDialogTitle>
        <AlertDialogDescription>{dict.automationPage.secretBody}</AlertDialogDescription>
      </AlertDialogHeader>
      <div className="grid min-w-0 gap-3">
        {value.url ? row(copy.url, `${window.location.origin}${value.url}`) : null}
        {row(copy.secretLabel, value.secret)}
        <p className="text-xs break-all text-muted-foreground">
          {copy.header}: <code className="font-mono">X-DS-Signature: t=&lt;unix seconds&gt;,v1=&lt;hex HMAC-SHA256&gt;</code>
        </p>
        <div className="flex items-start gap-2">
          <Checkbox id={id} checked={saved} onCheckedChange={(checked) => setSaved(checked === true)} />
          <Label htmlFor={id} className="text-sm leading-snug font-normal">
            {copy.saved}
          </Label>
        </div>
      </div>
      <AlertDialogFooter>
        <Button type="button" disabled={!saved} onClick={onClose}>
          <X aria-hidden />
          {dict.common.close}
        </Button>
      </AlertDialogFooter>
    </>
  )
}
