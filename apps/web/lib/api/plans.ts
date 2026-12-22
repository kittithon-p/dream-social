import { z } from 'zod'

import { apiData, apiVoid } from './client'

/** Plans, quotas and billing (internal/plans, internal/billing). Every route answers 404 while the feature is off. */
export const LIMIT_KEYS = ['brands', 'social_accounts', 'members', 'scheduled_posts_per_month', 'storage_bytes', 'ai_usd_per_month', 'api_calls_per_month', 'owned_free_workspaces'] as const
export const FEATURE_KEYS = ['ai', 'automation', 'integrations', 'api_access'] as const

const text = z.string().nullish().transform((value) => value ?? '')
const optional = z.string().nullish().transform((value) => value ?? null)
const numbers = z.record(z.string(), z.number()).nullish().transform((value) => value ?? {})
const flags = z.record(z.string(), z.boolean()).nullish().transform((value) => value ?? {})

export const planOverviewSchema = z.object({
  enabled: z.boolean(),
  code: text,
  name: text,
  source: text,
  limits: z.array(z.object({ key: z.string(), limit: z.number(), used: z.number() })).nullish().transform((value) => value ?? []),
  features: flags,
  month: text,
})
export type PlanOverview = z.infer<typeof planOverviewSchema>

export const billingStatusSchema = z.object({
  plan_code: optional,
  status: text,
  grace_until: optional,
  subscribed: z.boolean(),
  portal_available: z.boolean(),
  offers: z.array(z.object({ code: z.string(), name: z.string() })).nullish().transform((value) => value ?? []),
})
export type BillingStatus = z.infer<typeof billingStatusSchema>

export const planSchema = z.object({ code: z.string(), name: z.string(), limits: numbers, features: flags, price_id: text, archived: z.boolean().default(false) })
export type Plan = z.infer<typeof planSchema>

export const planWorkspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  override_plan: optional,
  subscription_plan: optional,
  subscription_status: optional,
  plan: planOverviewSchema,
})
export type PlanWorkspace = z.infer<typeof planWorkspaceSchema>

const urlSchema = z.object({ url: z.string().url() })
const ws = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`

export const plansApi = {
  own: (workspaceId: string) => apiData(`${ws(workspaceId)}/plan`, planOverviewSchema),
  billing: (workspaceId: string) => apiData(`${ws(workspaceId)}/billing`, billingStatusSchema),
  checkout: (workspaceId: string, planCode: string) => apiData(`${ws(workspaceId)}/billing/checkout`, urlSchema, { method: 'POST', body: { plan_code: planCode } }),
  portal: (workspaceId: string) => apiData(`${ws(workspaceId)}/billing/portal`, urlSchema, { method: 'POST' }),
  list: () => apiData('/operator/plans', z.array(planSchema).nullish().transform((value) => value ?? [])),
  save: (code: string, body: Pick<Plan, 'name' | 'limits' | 'features'> & { price_id?: string }) => apiData(`/operator/plans/${encodeURIComponent(code)}`, planSchema, { method: 'PUT', body }),
  archive: (code: string) => apiVoid(`/operator/plans/${encodeURIComponent(code)}`, { method: 'DELETE' }),
  workspaces: (q: string) => apiData('/operator/workspaces', z.array(planWorkspaceSchema).nullish().transform((value) => value ?? []), { query: { q: q || undefined } }),
  assign: (workspaceId: string, planCode: string) => apiVoid(`/operator/workspaces/${encodeURIComponent(workspaceId)}/plan`, { method: 'PUT', body: { plan_code: planCode } }),
  unassign: (workspaceId: string) => apiVoid(`/operator/workspaces/${encodeURIComponent(workspaceId)}/plan`, { method: 'DELETE' }),
}
