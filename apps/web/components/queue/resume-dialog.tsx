'use client'

import { Play } from 'lucide-react'
import { useId, useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'

export type Overdue = 'spread' | 'publish_now' | 'draft'

/** What happens to posts whose time passed while the queue was paused is chosen here, before resuming. */
export function ResumeDialog({ open, pending, onClose, onResume }: { open: boolean; pending: boolean; onClose: () => void; onResume: (overdue: Overdue) => void }) {
  const { dict } = useI18n()
  return (
    <Dialog open={open} onOpenChange={(next) => (next || pending ? undefined : onClose())}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{dict.resumeDialog.title}</DialogTitle>
          <DialogDescription>{dict.resumeDialog.body}</DialogDescription>
        </DialogHeader>
        {open ? <Choices pending={pending} onClose={onClose} onResume={onResume} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function Choices({ pending, onClose, onResume }: { pending: boolean; onClose: () => void; onResume: (overdue: Overdue) => void }) {
  const { dict } = useI18n()
  const { can } = useApp()
  const id = useId()
  const [choice, setChoice] = useState<Overdue>('spread')
  const options: Overdue[] = can('posts.publish') ? ['spread', 'publish_now', 'draft'] : ['spread', 'draft']
  return (
    <form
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
            </span>
          </label>
        ))}
      </fieldset>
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
