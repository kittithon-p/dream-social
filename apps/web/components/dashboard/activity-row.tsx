'use client'


import { Glyph } from '@/components/common/glyph'
import { subjectIcon } from '@/lib/icons/map'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import type { AuditLog } from '@/lib/api/schemas'
import { actionLabel, targetName } from '@/lib/pages/audit'

export function actorLabel(entry: AuditLog, dict: { activity: { actorTypes: Record<string, string> } }): string {
  if (entry.actor_type === 'api_key') return entry.actor_key_name ?? dict.activity.actorTypes.api_key ?? 'API key'
  if (entry.actor_type === 'system') return dict.activity.actorTypes.system ?? 'System'
  return entry.actor_name || entry.actor_email || dict.activity.actorTypes.user || 'User'
}

export function ActivityRow({ entry }: { entry: AuditLog }) {
  const { dict } = useI18n()
  const label = actionLabel(entry.action, dict.audit)
  const name = targetName(entry.metadata)
  // What happened; who did it is named in the text.
  return (
    <li className="flex items-start gap-3 py-3">
      <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground" aria-hidden>
        <Glyph icon={subjectIcon(entry.action)} className="size-3.5" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-sm">
          <span className="font-medium">{actorLabel(entry, dict)}</span>{' '}
          {label ? <span title={entry.action}>{label}</span> : <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{entry.action}</code>}
        </p>
        {name ? <p className="truncate text-xs text-muted-foreground">{name}</p> : null}
      </div>
      <Time value={entry.created_at} relative className="shrink-0 text-xs text-muted-foreground" />
    </li>
  )
}
