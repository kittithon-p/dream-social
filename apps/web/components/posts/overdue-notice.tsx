'use client'

import { CalendarClock, CircleAlert, XCircle, Zap } from 'lucide-react'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'

/** The reason code of a destination that waits because it is too late to be sent by itself. */
export const OVERDUE_REASON = 'overdue_needs_decision'

/** A post that waits for a person: publish it now, give it a new time or cancel it. */
export function OverdueNotice({ text, busy, locked, onPublish, onReschedule, onCancel }: { text: string; busy: boolean; locked: boolean; onPublish: () => void; onReschedule: () => void; onCancel: () => void }) {
  const { dict } = useI18n()
  const { can } = useApp()
  return (
    <div role="alert" className="space-y-2 rounded-md border border-warning/40 bg-warning-subtle px-3 py-3 text-sm text-warning-subtle-foreground">
      <p className="flex items-start gap-2 font-medium">
        <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
        {text}
      </p>
      <div className="flex flex-wrap gap-2 ps-6">
        {can('posts.publish') ? (
          <Button type="button" size="sm" onClick={onPublish} disabled={busy || locked}>
            <Zap aria-hidden />
            {dict.composer.actions.publishNow}
          </Button>
        ) : null}
        {can('posts.schedule') ? (
          <Button type="button" size="sm" variant="outline" className="bg-card" onClick={onReschedule} disabled={busy || locked}>
            <CalendarClock aria-hidden />
            {dict.overdue.newTime}
          </Button>
        ) : null}
        {can('posts.schedule') ? (
          <Button type="button" size="sm" variant="ghost" onClick={onCancel} disabled={busy}>
            <XCircle aria-hidden />
            {dict.postDetail.actions.cancel}
          </Button>
        ) : null}
      </div>
    </div>
  )
}
