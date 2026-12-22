'use client'

import { X } from 'lucide-react'
import { useId, useState } from 'react'

import { CopyButton } from '@/components/common/copy-button'
import { useI18n } from '@/components/providers/i18n-provider'
import { AlertDialog, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import type { Integration } from '@/lib/api/integrations'
import { signatureHeader } from '@/lib/pages/integrations'

/** Shows a new webhook secret exactly once; closing requires saying it was stored. */
export function SecretDialog({ integration, onClose }: { integration: Integration | null; onClose: () => void }) {
  return (
    <AlertDialog open={integration !== null}>
      <AlertDialogContent>{integration ? <Body key={integration.id} integration={integration} onClose={onClose} /> : null}</AlertDialogContent>
    </AlertDialog>
  )
}

function Body({ integration, onClose }: { integration: Integration; onClose: () => void }) {
  const { dict } = useI18n()
  const copy = dict.integrationsPage.secret
  const [saved, setSaved] = useState(false)
  const id = useId()
  const url = `${window.location.origin}${integration.webhook_path}`
  const row = (label: string, value: string) => (
    <div className="grid gap-1">
      <span className="text-xs font-medium text-muted-foreground">{label}</span>
      <div className="flex items-start gap-2">
        <code className="min-w-0 flex-1 rounded bg-muted px-2 py-1.5 font-mono text-xs break-all">{value}</code>
        <CopyButton value={value} />
      </div>
    </div>
  )
  return (
    <>
      <AlertDialogHeader>
        <AlertDialogTitle>{copy.title}</AlertDialogTitle>
        <AlertDialogDescription>{copy.body}</AlertDialogDescription>
      </AlertDialogHeader>
      <div className="grid min-w-0 gap-3">
        {row(copy.url, url)}
        {row(copy.secretLabel, integration.webhook_secret)}
        <p className="text-xs break-all text-muted-foreground">
          {copy.header}: <code className="font-mono">{signatureHeader(integration.type)}</code>
        </p>
        <div className="flex items-start gap-2">
          <Checkbox id={id} checked={saved} onCheckedChange={(value) => setSaved(value === true)} />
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
