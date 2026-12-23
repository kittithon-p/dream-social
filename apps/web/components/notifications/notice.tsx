'use client'

import { Check, TriangleAlert } from 'lucide-react'
import Link from 'next/link'

import { Glyph } from '@/components/common/glyph'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import type { Notification } from '@/lib/api/content-schemas'
import { subjectIcon } from '@/lib/icons/map'
import { internalPath } from '@/lib/pages/notifications'
import { cn } from '@/lib/utils'

/** One notice, as the bell and the notices page show it. Opening it, or the button, marks it read. */
export function Notice({ item, onRead, onOpen }: { item: Notification; onRead: () => void; onOpen?: () => void }) {
  const { dict } = useI18n()
  const copy = dict.notifications
  const href = internalPath(item.link_path)
  const read = () => (item.read_at ? undefined : onRead())
  const body = (
    <>
      <p className={cn('text-sm', !item.read_at && 'font-semibold')}>
        {!item.read_at ? <span className="sr-only">{copy.unread}: </span> : null}
        <Glyph
          icon={item.severity === 'critical' ? TriangleAlert : subjectIcon(item.type)}
          className={cn('me-1.5 inline size-3.5 align-text-bottom', item.severity === 'critical' ? 'text-destructive' : 'text-muted-foreground')}
        />
        {item.severity !== 'info' ? <span className={item.severity === 'critical' ? 'text-destructive' : 'text-warning-subtle-foreground'}>[{copy.severities[item.severity]}] </span> : null}
        <bdi>{item.title}</bdi>
      </p>
      {item.body ? <p className="text-xs text-muted-foreground">{item.body}</p> : null}
      <p className="text-xs text-muted-foreground">
        <Time value={item.created_at} relative />
      </p>
    </>
  )
  if (href) {
    return (
      <Link
        href={href}
        onClick={() => {
          read()
          onOpen?.()
        }}
        className="block space-y-0.5 px-3 py-2.5 hover:bg-muted"
      >
        {body}
      </Link>
    )
  }
  return (
    <div className="space-y-0.5 px-3 py-2.5">
      {body}
      {!item.read_at ? (
        <Button type="button" variant="link" size="xs" className="h-auto px-0" onClick={read}>
          <Check aria-hidden />
          {copy.markRead}
        </Button>
      ) : null}
    </div>
  )
}
