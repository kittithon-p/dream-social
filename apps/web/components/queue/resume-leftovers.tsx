'use client'

import { CircleAlert, X } from 'lucide-react'

import { IconButton } from '@/components/common/icon-button'
import { useI18n } from '@/components/providers/i18n-provider'
import type { PauseResponse } from '@/lib/api/content-schemas'

/** After resuming: what was left held, and why, plus what the posting rules moved to later. */
export function ResumeLeftovers({ result, onClose }: { result: PauseResponse; onClose: () => void }) {
  const { dict, t } = useI18n()
  const copy = dict.resumeDialog.left
  const shown = (
    [
      [result.not_moved.waits_for_decision, copy.waitsForDecision],
      [result.not_moved.in_progress, copy.inProgress],
      [result.not_moved.no_time, copy.noTime],
      [result.delayed_by_rules, copy.delayed],
    ] as const
  ).filter(([count]) => count > 0)
  if (shown.length === 0) return null
  return (
    <div role="status" className="flex items-start gap-2 rounded-md border border-warning/40 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">
      <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
      <ul className="min-w-0 flex-1 space-y-1">
        {shown.map(([count, text]) => (
          <li key={text}>{t(text, { count })}</li>
        ))}
      </ul>
      <IconButton label={dict.common.close} icon={X} className="size-6" onClick={onClose} />
    </div>
  )
}
