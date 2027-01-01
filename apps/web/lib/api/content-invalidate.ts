import type { QueryClient } from '@tanstack/react-query'

import { contentKeys } from './content-keys'

/** Invalidates every post-derived query (lists, detail, calendar, queue, approvals, notifications, repeat series). */
export async function invalidateContent(queryClient: QueryClient, workspaceId: string) {
  await Promise.all(
    [contentKeys.postsRoot, contentKeys.calendarRoot, contentKeys.queueRoot, contentKeys.approvals, contentKeys.notifications, contentKeys.seriesRoot].map((root) =>
      queryClient.invalidateQueries({ queryKey: root(workspaceId) }),
    ),
  )
}
