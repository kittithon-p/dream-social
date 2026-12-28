'use client'

import { Loader2 } from 'lucide-react'

import { useI18n } from '@/components/providers/i18n-provider'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'

/** Confirmation for destructive actions. Stays open while `pending` so errors surface via toast. */
export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  onConfirm,
  pending = false,
  ready = true,
  destructive = true,
  children,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: string
  confirmLabel: string
  onConfirm: () => void
  pending?: boolean
  /** False while what the question is about cannot be read yet: nobody confirms unseen. */
  ready?: boolean
  destructive?: boolean
  /** What the question is about, when a sentence is not enough. */
  children?: React.ReactNode
}) {
  const { dict } = useI18n()
  return (
    <AlertDialog open={open} onOpenChange={(next) => (pending ? undefined : onOpenChange(next))}>
      {/* A long text scrolls between the question and the buttons, which stay in reach on a short screen. */}
      <AlertDialogContent className={children ? 'flex flex-col' : undefined}>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        {children ? (
          // Focusable, so that the keyboard can scroll it too.
          <div role="region" aria-label={title} tabIndex={0} className="min-h-24 overflow-y-auto rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring">
            {children}
          </div>
        ) : null}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending}>{dict.common.cancel}</AlertDialogCancel>
          <Button type="button" variant={destructive ? 'destructive' : 'default'} onClick={onConfirm} disabled={pending || !ready} aria-busy={pending}>
            {pending ? <Loader2 className="animate-spin" aria-hidden /> : null}
            {confirmLabel}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
