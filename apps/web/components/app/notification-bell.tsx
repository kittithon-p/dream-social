'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Bell } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'

import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { contentApi } from '@/lib/api/content-endpoints'
import { useNotifications } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'

import { Notice } from '@/components/notifications/notice'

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

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type="button" variant="ghost" size="icon" className="relative" aria-label={t(copy.open, { count: unread })}>
          <Bell aria-hidden />
          {unread > 0 ? (
            // Drawn by CSS: the count is already in the button's name, not one of its words.
            <span aria-hidden data-count={unread > 99 ? '99+' : unread} className="tabular absolute top-0.5 end-0.5 min-w-4 rounded-full bg-destructive px-1 text-[0.65rem] leading-4 font-semibold text-destructive-foreground before:content-[attr(data-count)]" />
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
          ) : unreadable(query) ? (
            <ErrorState compact className="m-2" error={query.error} onRetry={() => void query.refetch()} />
          ) : query.data.data.length === 0 ? (
            <p className="p-4 text-sm text-muted-foreground">{copy.empty}</p>
          ) : (
            <ul className="divide-y divide-border">
              {query.data.data.map((item) => (
                <li key={item.id}>
                  <Notice item={item} onRead={() => mark.mutate([item.id])} onOpen={() => setOpen(false)} />
                </li>
              ))}
            </ul>
          )}
        </div>
        <Link href="/notifications" onClick={() => setOpen(false)} className="block border-t border-border px-3 py-2 text-center text-sm font-medium text-primary hover:bg-muted">
          {copy.seeAll}
        </Link>
      </PopoverContent>
    </Popover>
  )
}
