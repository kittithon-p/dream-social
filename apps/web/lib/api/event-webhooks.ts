import { z } from 'zod'

import { apiData, apiPage, apiVoid, newIdempotencyKey, type CursorPage } from './client'

/** Signed webhooks about posts and approvals (internal/events). */
export const EVENT_NAMES = ['post.published', 'post.failed', 'post.unknown', 'post.review_requested', 'approval.decided'] as const

const text = z.string().nullish().transform((value) => value ?? '')
const optional = z.string().nullish().transform((value) => value ?? null)
const names = z.array(z.string()).nullish().transform((value) => value ?? [])

export const eventWebhookSchema = z.object({
  id: z.string(),
  brand_id: optional,
  name: text,
  url: z.string(),
  events: names,
  active: z.boolean(),
  failure_count: z.number().default(0),
  failing_since: optional,
  disabled_at: optional,
  disabled_reason: optional,
  created_at: z.string(),
  /** Present only in the answer that creates or rotates it. */
  secret: text,
})
export type EventWebhook = z.infer<typeof eventWebhookSchema>

const attemptSchema = z.object({
  at: z.string(),
  ok: z.boolean(),
  response_status: z.number().nullish().transform((value) => value ?? null),
  duration_ms: z.number().default(0),
  error: optional,
})

export const eventDeliverySchema = z.object({
  id: z.string(),
  delivery_id: text,
  event: z.string(),
  status: z.string(),
  created_at: z.string(),
  payload: z.unknown(),
  attempts: z.array(attemptSchema).nullish().transform((value) => value ?? []),
})
export type EventDelivery = z.infer<typeof eventDeliverySchema>

export interface EventWebhookInput {
  brand_id: string | null
  name: string
  url: string
  events: string[]
}

const base = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/event-webhooks`
const one = (workspaceId: string, id: string) => `${base(workspaceId)}/${encodeURIComponent(id)}`

export const eventWebhooksApi = {
  list: (workspaceId: string) => apiData(base(workspaceId), z.array(eventWebhookSchema).nullish().transform((value) => value ?? [])),
  create: (workspaceId: string, body: EventWebhookInput) => apiData(base(workspaceId), eventWebhookSchema, { method: 'POST', body, idempotencyKey: newIdempotencyKey() }),
  remove: (workspaceId: string, id: string) => apiVoid(one(workspaceId, id), { method: 'DELETE' }),
  rotate: (workspaceId: string, id: string) => apiData(`${one(workspaceId, id)}/rotate-secret`, eventWebhookSchema, { method: 'POST' }),
  enable: (workspaceId: string, id: string) => apiData(`${one(workspaceId, id)}/enable`, eventWebhookSchema, { method: 'POST' }),
  ping: (workspaceId: string, id: string) => apiVoid(`${one(workspaceId, id)}/ping`, { method: 'POST' }),
  deliveries: (workspaceId: string, id: string, cursor: string | null): Promise<CursorPage<EventDelivery>> =>
    apiPage(`${one(workspaceId, id)}/deliveries`, z.array(eventDeliverySchema).nullish().transform((value) => value ?? []), { query: { cursor: cursor ?? undefined } }),
  redeliver: (workspaceId: string, id: string, deliveryId: string) => apiVoid(`${one(workspaceId, id)}/deliveries/${encodeURIComponent(deliveryId)}/redeliver`, { method: 'POST' }),
}
