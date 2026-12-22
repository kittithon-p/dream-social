import { z } from 'zod'

import { apiData, apiVoid } from './client'

/** Model providers, usage and writing help (internal/ai). Keys are write-only: the API only says whether one is set. */
export const AI_PROVIDER_TYPES = ['openai', 'anthropic', 'gemini', 'openai_compatible', 'local'] as const
export type AiProviderType = (typeof AI_PROVIDER_TYPES)[number]
export const AI_TASKS = ['caption', 'rewrite', 'shorten', 'expand', 'hashtags', 'cta', 'first_comment', 'image_prompt', 'reel_script', 'content_calendar', 'repurpose'] as const
export type AiTask = (typeof AI_TASKS)[number]

const text = z.string().nullish().transform((value) => value ?? '')
const optionalNumber = z.number().nullish().transform((value) => value ?? null)
const list = <T extends z.ZodType>(item: T) => z.array(item).nullish().transform((value) => value ?? [])

const modelSchema = z.object({ name: z.string(), input_usd_per_mtok: z.number().optional(), output_usd_per_mtok: z.number().optional(), usd_thb: z.number().optional() })
export type AiModel = z.infer<typeof modelSchema>

const providerSchema = z.object({
  id: z.string(),
  provider: z.string(),
  name: z.string(),
  base_url: z.string().nullish().transform((value) => value ?? null),
  has_api_key: z.boolean().default(false),
  models: list(modelSchema),
  default_model: text,
  is_default: z.boolean().default(false),
  enabled: z.boolean().default(true),
})
export type AiProvider = z.infer<typeof providerSchema>

export interface AiProviderInput {
  provider?: AiProviderType
  name?: string
  base_url?: string
  api_key?: string
  models?: AiModel[]
  default_model?: string
  is_default?: boolean
  enabled?: boolean
}

const usageSchema = z.object({
  brand_id: z.string().nullish().transform((value) => value ?? null),
  provider: z.string(),
  model: z.string(),
  task: z.string(),
  status: z.string(),
  calls: z.number(),
  input_tokens: z.number(),
  output_tokens: z.number(),
  cost_usd: optionalNumber,
  unknown_cost_calls: z.number().default(0),
})
export type AiUsageRow = z.infer<typeof usageSchema>

export const aiResultSchema = z.object({
  text: z.string(),
  issues: list(z.object({ kind: z.string(), text: z.string() })),
  needs_review: z.boolean().default(true),
  provider: text,
  model: text,
  truncated: z.boolean().default(false),
  cost_usd: optionalNumber,
})
export type AiResult = z.infer<typeof aiResultSchema>

const base = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/ai`

export const aiApi = {
  providers: (ws: string) => apiData(`${base(ws)}/providers`, list(providerSchema)),
  createProvider: (ws: string, body: AiProviderInput) => apiData(`${base(ws)}/providers`, providerSchema, { method: 'POST', body }),
  updateProvider: (ws: string, id: string, body: AiProviderInput) => apiData(`${base(ws)}/providers/${encodeURIComponent(id)}`, providerSchema, { method: 'PATCH', body }),
  removeProvider: (ws: string, id: string) => apiVoid(`${base(ws)}/providers/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  status: (ws: string) => apiData(`${base(ws)}/status`, z.object({ configured: z.boolean() })),
  usage: (ws: string, query: { month?: string; brand_id?: string }) => apiData(`${base(ws)}/usage`, list(usageSchema), { query }),
  generate: (ws: string, body: { brand_id: string; task: AiTask; text?: string; instructions?: string; platform?: string }) =>
    apiData(`${base(ws)}/generate`, aiResultSchema, { method: 'POST', body }),
}
