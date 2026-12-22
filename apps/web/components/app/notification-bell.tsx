'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Bell, Check, TriangleAlert } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'

import { Glyph } from '@/components/common/glyph'
import { subjectIcon } from '@/lib/icons/map'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { contentApi } from '@/lib/api/content-endpoints'
import { useNotifications } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import type { Notification } from '@/lib/api/content-schemas'
import { errorMessage } from '@/lib/errors'
import { internalPath } from '@/lib/pages/notifications'
import { cn } from '@/lib/utils'

import { useApp } from './app-context'

export function NotificationBell() {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const queryClient = useQueryClient()
  const query = useNotifications(workspaceId)
  const [open, setOpen] = useState(false)
  const unread = query.data?.unread_count ?? 0
  const copy = dict.notifications
  const mark = useMutation({
    mutationFn: (ids?: string[]) => contentApi.notifications.markRead(workspaceId, ids),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: contentKeys.notifications(workspaceId) }),
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  const body = (item: Notification) => (
    <>
      <p className={cn('text-sm', !item.read_at && 'font-semibold')}>
        {!item.read_at ? <span className="sr-only">{copy.unread}: </span> : null}
        <SubjectGlyph code={item.type} severity={item.severity} />
        {item.severity !== 'info' ? <span className={item.severity === 'critical' ? 'text-destructive' : 'text-warning-subtle-foreground'}>[{copy.severities[item.severity]}] </span> : null}
        <bdi>{item.title}</bdi>
      </p>
      {item.body ? <p className="text-xs text-muted-foreground">{item.body}</p> : null}
      <p className="text-xs text-muted-foreground">
        <Time value={item.created_at} relative />
      </p>
    </>
  )

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type="button" variant="ghost" size="icon" className="relative" aria-label={t(copy.open, { count: unread })}>
          <Bell aria-hidden />
          {unread > 0 ? (
            <span aria-hidden className="tabular absolute top-0.5 end-0.5 min-w-4 rounded-full bg-destructive px-1 text-[0.65rem] leading-4 font-semibold text-destructive-foreground">
              {unread > 99 ? '99+' : unread}
            </span>
          ) : null}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-80 p-0">
        <div className="flex items-center justify-between gap-2 border-b border-border px-3 py-2">
          <h2 className="text-sm font-semibold">{copy.title}</h2>
          <Button type="button" variant="ghost" size="xs" disabled={unread === 0 || mark.isPending} onClick={() => mark.mutate(undefined)}>
            {copy.markAll}
          </Button>
        </div>
        <div className="max-h-96 overflow-y-auto">
          {query.isPending ? (
            <LoadingState className="p-3" rows={3} />
          ) : query.isError ? (
            <ErrorState compact className="m-2" error={query.error} onRetry={() => void query.refetch()} />
          ) : query.data.data.length === 0 ? (
            <p className="p-4 text-sm text-muted-foreground">{copy.empty}</p>
          ) : (
            <ul className="divide-y divide-border">
              {query.data.data.map((item) => {
                const href = internalPath(item.link_path)
                const read = () => (item.read_at ? undefined : mark.mutate([item.id]))
                return (
                  <li key={item.id}>
                    {href ? (
                      <Link
                        href={href}
                        onClick={() => {
                          read()
                          setOpen(false)
                        }}
                        className="block space-y-0.5 px-3 py-2.5 hover:bg-muted"
                      >
                        {body(item)}
                      </Link>
                    ) : (
                      <div className="space-y-0.5 px-3 py-2.5">
                        {body(item)}
                        {!item.read_at ? (
                          <Button type="button" variant="link" size="xs" className="h-auto px-0" onClick={read}>
                            <Check aria-hidden />
              {copy.markRead}
                          </Button>
                        ) : null}
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}

function SubjectGlyph({ code, severity }: { code: string; severity: string }) {
  return <Glyph icon={severity === 'critical' ? TriangleAlert : subjectIcon(code)} className={cn('me-1.5 inline size-3.5 align-text-bottom', severity === 'critical' ? 'text-destructive' : 'text-muted-foreground')} />
}
