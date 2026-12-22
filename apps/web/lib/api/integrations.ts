import { z } from 'zod'

import { apiData, apiPage, apiVoid, newIdempotencyKey, type CursorPage } from './client'

/** CMS connections and source articles (internal/integrations). */
export const INTEGRATION_TYPES = ['ghost', 'wordpress', 'custom_cms', 'rss', 'generic_webhook'] as const
export type IntegrationType = (typeof INTEGRATION_TYPES)[number]

const text = z.string().nullish().transform((value) => value ?? '')
const optional = z.string().nullish().transform((value) => value ?? null)

export const integrationSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  type: z.string(),
  name: z.string(),
  base_url: optional,
  config: z.record(z.string(), z.unknown()).nullish().transform((value) => value ?? {}),
  status: z.string(),
  has_credentials: z.boolean().default(false),
  webhook_path: text,
  /** Present only in the create and rotate responses. */
  webhook_secret: text,
  last_synced_at: optional,
  last_error: optional,
})
export type Integration = z.infer<typeof integrationSchema>

export const articleSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  integration_id: optional,
  url: z.string(),
  title: text,
  excerpt: text,
  body_text: text,
  tags: z.array(z.string()).nullish().transform((value) => value ?? []),
  status: z.string(),
  published_at: optional,
  expires_at: optional,
  updated_at: z.string(),
})
export type Article = z.infer<typeof articleSchema>

const testResultSchema = z.object({ connected: z.boolean(), name: text, error: text })
const syncResultSchema = z.object({ new_or_changed: z.number().default(0), failed: z.number().default(0), error: text })

export interface IntegrationCredentials {
  admin_api_key?: string
  username?: string
  app_password?: string
}

export interface IntegrationInput {
  brand_id?: string
  type?: IntegrationType
  name?: string
  base_url?: string
  config?: { poll_minutes?: number }
  status?: 'active' | 'paused'
  credentials?: IntegrationCredentials
}

const root = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`
const one = (workspaceId: string, id: string) => `${root(workspaceId)}/integrations/${encodeURIComponent(id)}`

export const integrationsApi = {
  list: (workspaceId: string) => apiData(`${root(workspaceId)}/integrations`, z.array(integrationSchema).nullish().transform((value) => value ?? [])),
  create: (workspaceId: string, body: IntegrationInput) => apiData(`${root(workspaceId)}/integrations`, integrationSchema, { method: 'POST', body, idempotencyKey: newIdempotencyKey() }),
  update: (workspaceId: string, id: string, body: IntegrationInput) => apiData(one(workspaceId, id), integrationSchema, { method: 'PATCH', body }),
  remove: (workspaceId: string, id: string) => apiVoid(one(workspaceId, id), { method: 'DELETE' }),
  rotateSecret: (workspaceId: string, id: string, revokePrevious: boolean) =>
    apiData(`${one(workspaceId, id)}/rotate-secret`, integrationSchema, { method: 'POST', query: { revoke_previous: revokePrevious ? true : undefined } }),
  revokePrevious: (workspaceId: string, id: string) => apiData(`${one(workspaceId, id)}/revoke-previous-secret`, integrationSchema, { method: 'POST' }),
  test: (workspaceId: string, id: string) => apiData(`${one(workspaceId, id)}/test`, testResultSchema, { method: 'POST' }),
  sync: (workspaceId: string, id: string) => apiData(`${one(workspaceId, id)}/sync`, syncResultSchema, { method: 'POST' }),
  articles: (workspaceId: string, params: { brand_id?: string; status?: string; cursor?: string | null }): Promise<CursorPage<Article>> =>
    apiPage(`${root(workspaceId)}/articles`, z.array(articleSchema), { query: { ...params, status: params.status || undefined, cursor: params.cursor ?? undefined } }),
  article: (workspaceId: string, id: string) => apiData(`${root(workspaceId)}/articles/${encodeURIComponent(id)}`, articleSchema),
  importArticle: (workspaceId: string, body: { brand_id: string; url: string }) =>
    apiData(`${root(workspaceId)}/articles/import`, articleSchema, { method: 'POST', body }),
}
