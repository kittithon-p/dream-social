'use client'

import { useQuery } from '@tanstack/react-query'

import { useApp } from '@/components/app/app-context'
import { plansApi } from '@/lib/api/plans'

/**
 * The workspace's plan. While plans are switched off the server answers 404 and nothing about plans is shown, so
 * an error simply means "no plan here".
 */
export function usePlan() {
  const { workspaceId } = useApp()
  return useQuery({ queryKey: ['workspaces', workspaceId, 'plan'], queryFn: () => plansApi.own(workspaceId), staleTime: 5 * 60_000, retry: false })
}

export function useBilling(enabled: boolean) {
  const { workspaceId, can } = useApp()
  return useQuery({ queryKey: ['workspaces', workspaceId, 'billing'], queryFn: () => plansApi.billing(workspaceId), enabled: enabled && can('billing.manage'), staleTime: 5 * 60_000, retry: false })
}
