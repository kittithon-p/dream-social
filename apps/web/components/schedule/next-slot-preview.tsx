'use client'

import { useQueries } from '@tanstack/react-query'

import { WaitingText } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { usePost } from '@/lib/api/content-hooks'
import { postingScheduleApi } from '@/lib/api/posting-schedule'
import { formatDateTime } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'

/** The next free time of each account of a post, as it is now. Nothing is reserved until the post is scheduled. */
export function NextSlotPreview({ workspaceId, postId, timeZone, accountNames }: { workspaceId: string; postId: string; timeZone: string; accountNames: ReadonlyMap<string, string> }) {
  const { dict, locale } = useI18n()
  const post = usePost(workspaceId, postId)
  const targets = post.data?.version.targets ?? []
  const kind = post.data?.post.content_kind ?? ''
  const slots = useQueries({
    queries: targets.map((target) => ({
      queryKey: ['next-slot', workspaceId, target.social_account_id, kind],
      queryFn: () => postingScheduleApi.nextSlots(workspaceId, target.social_account_id, kind),
      staleTime: 0,
    })),
  })
  if (targets.length === 0) return null
  return (
    <dl className="grid gap-1 rounded-md border border-border px-3 py-2 text-sm">
      {targets.map((target, index) => {
        const query = slots[index]
        const at = query?.data?.times[0]
        return (
          <div key={target.id} className="flex flex-wrap justify-between gap-x-3">
            <dt>
              <bdi>{accountNames.get(target.id) ?? dict.postingSchedule.oneAccount}</bdi>
            </dt>
            <dd className="text-muted-foreground" aria-live="polite" suppressHydrationWarning>
              {/* A failed request (a disconnected account, say) is not the same as a full schedule. */}
              {at ? formatDateTime(at, { locale, timeZone }) : query?.isPending ? <WaitingText pending label={dict.common.loading}>{'\u00a0'}</WaitingText> : query?.isError ? errorMessage(query.error, dict) : dict.postingSchedule.noFreeTime}
            </dd>
          </div>
        )
      })}
    </dl>
  )
}
