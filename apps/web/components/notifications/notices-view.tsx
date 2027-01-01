'use client'

import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { BellOff, CheckCheck, Settings } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Kept, WaitingText } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { contentApi } from '@/lib/api/content-endpoints'
import { keepInWorkspace } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import { noticesApi, NOTIFICATION_KINDS } from '@/lib/api/notifications'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { useAnswered } from '@/lib/hooks/use-answered'

import { Notice } from './notice'

export function NoticesView() {
  const { dict } = useI18n()
  const { workspaceId, selectedBrand } = useApp()
  const copy = dict.noticesPage
  const queryClient = useQueryClient()
  const [unread, setUnread] = useState(false)
  const [kind, setKind] = useState('')
  const filter = { unread, kind, brand_id: selectedBrand?.id }
  const query = useInfiniteQuery({
    queryKey: [...contentKeys.notifications(workspaceId), 'page', filter],
    queryFn: ({ pageParam }) => noticesApi.page(workspaceId, filter, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
    placeholderData: keepInWorkspace(workspaceId),
  })
  const mark = useMutation({
    mutationFn: (ids?: string[]) => contentApi.notifications.markRead(workspaceId, ids),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: contentKeys.notifications(workspaceId) }),
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const items = query.data?.pages.flatMap((page) => page.data) ?? []
  const unreadCount = query.data?.pages[0]?.unread_count ?? 0
  // What is said about an empty list is said about the filter whose answer is on screen.
  const filtered = useAnswered(unread || kind !== '' || Boolean(selectedBrand), query.isPlaceholderData)
  const kinds = dict.noticeKinds as Record<string, { title: string }>

  return (
    <div className="max-w-3xl space-y-4">
      <PageHeader
        title={dict.notifications.title}
        description={copy.subtitle}
        actions={
          <>
            <Link href="/settings?tab=notifications" className={buttonVariants({ variant: 'ghost', size: 'sm' })}>
              <Settings aria-hidden />
              {copy.preferences}
            </Link>
            <Button type="button" variant="outline" size="sm" disabled={unreadCount === 0 || mark.isPending} onClick={() => mark.mutate(undefined)}>
              <CheckCheck aria-hidden />
              {dict.notifications.markAll}
            </Button>
          </>
        }
      />
      <div className="flex flex-wrap items-center gap-3">
        <div className="flex gap-1" role="group" aria-label={copy.show}>
          {([false, true] as const).map((value) => (
            <Button key={String(value)} type="button" size="sm" variant={unread === value ? 'default' : 'outline'} aria-pressed={unread === value} onClick={() => setUnread(value)}>
              {value ? dict.notifications.unread : copy.all}
            </Button>
          ))}
        </div>
        <NativeSelect size="sm" aria-label={copy.kind} value={kind} onChange={(event) => setKind(event.target.value)}>
          <NativeSelectOption value="">{copy.allKinds}</NativeSelectOption>
          {NOTIFICATION_KINDS.map((value) => (
            <NativeSelectOption key={value} value={value}>
              {kinds[value]?.title ?? value}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      {query.isPending ? (
        <LoadingState rows={6} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={BellOff} title={filtered ? copy.noneForFilter : dict.notifications.empty} />
      ) : (
        <Kept busy={query.isPlaceholderData}>
          <ul className="divide-y divide-border rounded-lg border border-border bg-card">
            {items.map((item) => (
              <li key={item.id}>
                <Notice item={item} onRead={() => mark.mutate([item.id])} />
              </li>
            ))}
          </ul>
        </Kept>
      )}
      {query.hasNextPage ? (
        <Button type="button" variant="outline" disabled={query.isFetchingNextPage || query.isPlaceholderData} onClick={() => void query.fetchNextPage()}>
          <WaitingText pending={query.isFetchingNextPage} label={dict.common.loading}>{dict.common.loadMore}</WaitingText>
        </Button>
      ) : null}
    </div>
  )
}
