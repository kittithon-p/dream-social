/**
 * What the menu, the top bar and the banners above a page show. The server asks for it before it draws the frame, and
 * the browser asks for it before it swaps the frame of one workspace for that of another.
 */
import type { QueryClient } from '@tanstack/react-query'

import { hasPermission } from '@/lib/permissions'

import { billingQuery, brandsQuery, notificationsQuery, planQuery, workspaceQuery } from './queries'

/** Rejects when the workspace itself cannot be read; anything else that fails is asked for again by what shows it. */
export async function loadFrame(client: QueryClient, workspaceId: string): Promise<void> {
  const detail = await client.fetchQuery(workspaceQuery(workspaceId))
  const can = (permission: string) => hasPermission(detail.access, permission)
  const billing = async () => {
    const plan = await client.fetchQuery(planQuery(workspaceId))
    if (plan.enabled && detail.billing_enabled && can('billing.manage')) await client.fetchQuery(billingQuery(workspaceId))
  }
  await Promise.allSettled([
    can('brands.read') ? client.fetchQuery(brandsQuery(workspaceId)) : null,
    client.fetchQuery(notificationsQuery(workspaceId)),
    detail.plans_enabled ? billing() : null,
  ])
}
