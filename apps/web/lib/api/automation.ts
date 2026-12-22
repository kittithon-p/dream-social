import { z } from 'zod'

import { apiData, apiPage, apiVoid, type CursorPage } from './client'

/** Trigger / condition / action rules (internal/automation). */
export const TRIGGERS = ['article_published', 'article_updated', 'article_unpublished', 'scheduled_time', 'deadline_approaching', 'post_published', 'post_failed', 'token_expiring', 'webhook_received', 'engagement_threshold'] as const
export type Trigger = (typeof TRIGGERS)[number]
export const ACTIONS = ['create_draft', 'request_approval', 'schedule_post', 'send_notification', 'cancel_post', 'call_webhook', 'update_post', 'create_reminder'] as const
export type ActionType = (typeof ACTIONS)[number]
export const OPERATORS = {
  platform: ['is', 'is_not'],
  category: ['is', 'is_not'],
  tag: ['has', 'has_not'],
  keyword: ['contains', 'not_contains'],
  date: ['before', 'after', 'weekday_is'],
  time: ['before', 'after'],
  approval_status: ['is', 'is_not'],
  content_status: ['is', 'is_not'],
  media_available: ['is'],
  budget_remaining: ['at_least'],
} as const
export type ConditionField = keyof typeof OPERATORS
export const THRESHOLD_METRICS = ['impressions', 'reach', 'views', 'likes', 'comments', 'shares', 'engagements', 'engagement_rate'] as const

export interface TriggerConfig {
  time?: string
  weekdays?: number[]
  days_before?: number
  metric?: string
  at_least?: number
  window_days?: number
}
export interface Condition {
  field?: string
  op?: string
  value?: string
  any?: Condition[]
}
export interface Action {
  type: string
  account_ids?: string[]
  template?: string
  use_ai?: boolean
  /** create_draft: put the article's own picture onto the draft. */
  attach_picture?: boolean
  message?: string
  webhook_id?: string
  days_before?: number
}

export interface AutomationRule {
  brand_id: string
  name: string
  description: string
  trigger_type: Trigger
  trigger_config: TriggerConfig
  conditions: Condition[]
  actions: Action[]
  max_runs_per_hour: number
  paused?: boolean
}

const text = z.string().nullish().transform((value) => value ?? '')
const optional = z.string().nullish().transform((value) => value ?? null)
const list = <T extends z.ZodType>(item: T) => z.array(item).nullish().transform((value) => value ?? [])
const object = <T>() => z.custom<T>().nullish()

const automationSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  name: z.string(),
  description: text,
  trigger_type: z.string(),
  trigger_config: object<TriggerConfig>().transform((value) => value ?? {}),
  conditions: object<Condition[]>().transform((value) => value ?? []),
  actions: object<Action[]>().transform((value) => value ?? []),
  status: z.string(),
  max_runs_per_hour: z.number(),
  last_run_at: optional,
  webhook_path: text,
  /** Present only when it is issued. */
  webhook_secret: text,
})
export type Automation = z.infer<typeof automationSchema>

const stepSchema = z.object({ type: z.string(), status: z.string(), detail: text })
const checkSchema = z.object({ condition: z.custom<Condition>(), result: z.boolean() })
const dryRunSchema = z.object({ would_run: z.boolean(), reason: text, checks: list(checkSchema), steps: list(stepSchema) })
export type DryRun = z.infer<typeof dryRunSchema>
const runSchema = z.object({
  id: z.string(),
  trigger: z.string(),
  status: z.string(),
  output: z.object({ checks: list(checkSchema), steps: list(stepSchema) }).partial().nullish(),
  error: optional,
  started_at: z.string(),
})
export type AutomationRun = z.infer<typeof runSchema>

const webhookSchema = z.object({ id: z.string(), brand_id: optional, name: z.string(), url: z.string(), failure_count: z.number().default(0), secret: text })
export type OutgoingWebhook = z.infer<typeof webhookSchema>

const root = (ws: string) => `/workspaces/${encodeURIComponent(ws)}`
const one = (ws: string, id: string) => `${root(ws)}/automations/${encodeURIComponent(id)}`

export const automationApi = {
  list: (ws: string) => apiData(`${root(ws)}/automations`, list(automationSchema)),
  create: (ws: string, body: AutomationRule) => apiData(`${root(ws)}/automations`, automationSchema, { method: 'POST', body }),
  replace: (ws: string, id: string, body: AutomationRule) => apiData(one(ws, id), automationSchema, { method: 'PUT', body }),
  remove: (ws: string, id: string) => apiVoid(one(ws, id), { method: 'DELETE' }),
  setPaused: (ws: string, id: string, paused: boolean) => apiData(`${one(ws, id)}/${paused ? 'pause' : 'resume'}`, automationSchema, { method: 'POST' }),
  rotateSecret: (ws: string, id: string) => apiData(`${one(ws, id)}/webhook-secret`, automationSchema, { method: 'POST' }),
  dryRun: (ws: string, id: string, body: { article_id?: string; post_id?: string }) => apiData(`${one(ws, id)}/dry-run`, dryRunSchema, { method: 'POST', body }),
  runs: (ws: string, id: string, cursor: string | null): Promise<CursorPage<AutomationRun>> => apiPage(`${one(ws, id)}/runs`, z.array(runSchema), { query: { cursor: cursor ?? undefined } }),
  retry: (ws: string, id: string, runId: string) => apiVoid(`${one(ws, id)}/runs/${encodeURIComponent(runId)}/retry`, { method: 'POST' }),
  webhooks: (ws: string) => apiData(`${root(ws)}/automation-webhooks`, list(webhookSchema)),
  createWebhook: (ws: string, body: { brand_id: string; name: string; url: string }) => apiData(`${root(ws)}/automation-webhooks`, webhookSchema, { method: 'POST', body }),
  removeWebhook: (ws: string, id: string) => apiVoid(`${root(ws)}/automation-webhooks/${encodeURIComponent(id)}`, { method: 'DELETE' }),
}
