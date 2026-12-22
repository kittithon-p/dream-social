'use client'

import { useQuery } from '@tanstack/react-query'

import { useApp } from '@/components/app/app-context'
import { plansApi } from '@/lib/api/plans'

/**
 * The workspace's plan. It is asked for only when the server says plans are switched on; otherwise the query stays
 * idle and nothing about plans is shown.
 */
export function usePlan() {
  const { workspaceId, workspaceQuery } = useApp()
  const enabled = workspaceQuery.data?.plans_enabled === true
  return useQuery({ queryKey: ['workspaces', workspaceId, 'plan'], queryFn: () => plansApi.own(workspaceId), enabled, staleTime: 5 * 60_000, retry: false })
}

export function useBilling(enabled: boolean) {
  const { workspaceId, workspaceQuery, can } = useApp()
  const on = workspaceQuery.data?.billing_enabled === true
  return useQuery({ queryKey: ['workspaces', workspaceId, 'billing'], queryFn: () => plansApi.billing(workspaceId), enabled: enabled && on && can('billing.manage'), staleTime: 5 * 60_000, retry: false })
}
