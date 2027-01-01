'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useCallback } from 'react'

import { useApp } from '@/components/app/app-context'
import { invalidateContent } from '@/lib/api/content-invalidate'

export function useInvalidateContent() {
  const queryClient = useQueryClient()
  const { workspaceId } = useApp()
  return useCallback(() => invalidateContent(queryClient, workspaceId), [queryClient, workspaceId])
}
