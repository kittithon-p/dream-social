'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useCallback } from 'react'

import { useApp } from '@/components/app/app-context'
import { contentKeys } from '@/lib/api/content-keys'

/** Invalidates every post-derived query (lists, detail, calendar, queue, approvals, notifications). */
export function useInvalidateContent() {
  const queryClient = useQueryClient()
  const { workspaceId } = useApp()
  return useCallback(async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: contentKeys.postsRoot(workspaceId) }),
      queryClient.invalidateQueries({ queryKey: contentKeys.calendarRoot(workspaceId) }),
      queryClient.invalidateQueries({ queryKey: contentKeys.queueRoot(workspaceId) }),
      queryClient.invalidateQueries({ queryKey: contentKeys.approvals(workspaceId) }),
      queryClient.invalidateQueries({ queryKey: contentKeys.notifications(workspaceId) }),
    ])
  }, [queryClient, workspaceId])
}
