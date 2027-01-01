import { z } from 'zod'

import { apiData, apiVoid } from './client'

/** Consent screen API (internal/oauthserver/authorize.go). */
const list = <T extends z.ZodType>(item: T) => z.array(item).nullish().transform((value) => value ?? [])
const text = z.string().nullish().transform((value) => value ?? '')

export const AUTHORIZE_PARAM_KEYS = ['response_type', 'client_id', 'redirect_uri', 'code_challenge', 'code_challenge_method', 'scope', 'state', 'resource'] as const
export type AuthorizeParams = Partial<Record<(typeof AUTHORIZE_PARAM_KEYS)[number], string>>

const scopeOptionSchema = z.object({
  scope: z.string(),
  requested: z.boolean(),
  allowed: z.boolean(),
  default_selected: z.boolean(),
  high_impact: z.boolean(),
  /** Why a scope is off or flagged; the text is oauthConsent.scopeReasons. */
  reason_code: text,
})
export type ScopeOption = z.infer<typeof scopeOptionSchema>

const consentWorkspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  role_key: z.string(),
  role_name: text,
  all_brands: z.boolean(),
  brands: list(z.object({ id: z.string(), name: z.string(), color: text })),
  scopes: list(scopeOptionSchema),
})
export type ConsentWorkspace = z.infer<typeof consentWorkspaceSchema>

export const consentDataSchema = z.object({
  client: z.object({ client_id: z.string(), client_name: text, client_uri: text, created_via: text }),
  redirect_uri: z.string(),
  resource: text,
  workspaces: list(consentWorkspaceSchema),
  params: z.record(z.string(), z.string()),
})
export type ConsentData = z.infer<typeof consentDataSchema>

export const decisionSchema = z.object({ redirect_to: z.string().min(1) })

const grantSchema = z.object({
  id: z.string(),
  client_id: z.string(),
  client_name: text,
  workspace_id: z.string(),
  /** null = every brand the user can access. */
  brand_ids: z.array(z.string()).nullable(),
  scopes: list(z.string()),
  created_at: z.string().nullish(),
  last_used_at: z.string().nullish(),
  expires_at: z.string().nullish(),
})
export type OAuthGrant = z.infer<typeof grantSchema>

export type Decision =
  | { approve: false }
  | { approve: true; workspace_id: string; brand_ids: string[] | null; scopes: string[] }

export const oauthApi = {
  grants: () => apiData('/oauth/grants', z.array(grantSchema)),
  revokeGrant: (grantId: string) => apiVoid(`/oauth/grants/${encodeURIComponent(grantId)}`, { method: 'DELETE' }),
  consent: (params: AuthorizeParams) => apiData('/oauth/authorize', consentDataSchema, { query: params }),
  decide: (params: Record<string, string>, decision: Decision) =>
    apiData('/oauth/authorize/decision', decisionSchema, { method: 'POST', body: { ...params, ...decision } }),
}
