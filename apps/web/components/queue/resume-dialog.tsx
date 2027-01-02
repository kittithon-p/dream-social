'use client'

import { useQuery } from '@tanstack/react-query'
import { Play } from 'lucide-react'
import { useId, useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { contentApi } from '@/lib/api/content-endpoints'
import { resumeTouches, type Overdue } from '@/lib/pages/queue'

export type { Overdue }

/** What happens to posts whose time passed while the queue was paused is chosen here, before resuming. */
export function ResumeDialog({ pauseId, pending, onClose, onResume }: { pauseId: string | null; pending: boolean; onClose: () => void; onResume: (overdue: Overdue) => void }) {
  const { dict } = useI18n()
  return (
    <Dialog open={pauseId !== null} onOpenChange={(next) => (next || pending ? undefined : onClose())}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{dict.resumeDialog.title}</DialogTitle>
          <DialogDescription>{dict.resumeDialog.body}</DialogDescription>
        </DialogHeader>
        {pauseId ? <Choices key={pauseId} pauseId={pauseId} pending={pending} onClose={onClose} onResume={onResume} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function Choices({ pauseId, pending, onClose, onResume }: { pauseId: string; pending: boolean; onClose: () => void; onResume: (overdue: Overdue) => void }) {
  const { dict, t } = useI18n()
  const { can, workspaceId } = useApp()
  const copy = dict.resumeDialog
  // Counted now: the numbers change as times pass, so they are never taken from an earlier look.
  const preview = useQuery({ queryKey: ['workspaces', workspaceId, 'resume-preview', pauseId], queryFn: () => contentApi.queue.resumePreview(workspaceId, pauseId), staleTime: 0, gcTime: 0 })
  const counts = preview.data
  const id = useId()
  const [choice, setChoice] = useState<Overdue>('spread')
  const options: Overdue[] = can('posts.publish') ? ['spread', 'publish_now', 'draft'] : ['spread', 'draft']
  return (
    <form
      method="post"
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        onResume(choice)
      }}
    >
      <fieldset className="grid gap-3">
        <legend className="sr-only">{dict.resumeDialog.title}</legend>
        {options.map((value) => (
          <label key={value} className="flex items-start gap-2 text-sm">
            <input type="radio" name={`${id}-overdue`} className="mt-1 size-4 accent-[var(--primary)]" checked={choice === value} onChange={() => setChoice(value)} />
            <span>
              <span className="font-medium">{dict.resumeDialog.options[value].title}</span>
              <span className="block text-xs text-muted-foreground">{dict.resumeDialog.options[value].body}</span>
              {counts ? (
                <span className="block text-xs font-medium">
                  {t(copy.counts[value], { count: resumeTouches(value, counts).moved })}
                  {resumeTouches(value, counts).stay > 0 ? ` ${t(copy.counts.stay, { count: resumeTouches(value, counts).stay })}` : ''}
                </span>
              ) : null}
            </span>
          </label>
        ))}
      </fieldset>
      {counts && (counts.on_time > 0 || counts.expired > 0) ? (
        <p className="text-xs text-muted-foreground">
          {counts.on_time > 0 ? t(copy.counts.onTime, { count: counts.on_time }) : ''}
          {counts.expired > 0 ? ` ${t(copy.counts.expired, { count: counts.expired })}` : ''}
        </p>
      ) : null}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose} disabled={pending}>
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={pending}>
          <Play aria-hidden />
          {dict.queuePage.resume}
        </Button>
      </DialogFooter>
    </form>
  )
}
