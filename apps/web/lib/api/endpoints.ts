import { z } from 'zod'

import { browserTimeZone, apiData, apiDataOrNothing, apiPage, apiVoid, newIdempotencyKey, type CursorPage } from './client'
import {
  acceptInvitationResultSchema,
  apiKeyCreatedSchema,
  apiKeyListSchema,
  auditLogListSchema,
  authConfigSchema,
  brandListSchema,
  brandSchema,
  invitationListSchema,
  invitationLookupSchema,
  invitationSchema,
  loginResultSchema,
  memberChangeSchema,
  memberListSchema,
  meSchema,
  permissionListSchema,
  recoveryCodesSchema,
  revokedCountSchema,
  roleListSchema,
  roleSchema,
  sessionListSchema,
  totpSetupSchema,
  userEnvelopeSchema,
  websiteListSchema,
  websiteSchema,
  workspaceDetailSchema,
  workspaceListSchema,
  workspaceSchema,
  type AISettings,
  type ApprovalPolicy,
  type AuditLog,
  type CmsType,
  type Locale,
  type PublishingRules,
} from './schemas'

const enc = encodeURIComponent
const ws = (workspaceId: string) => `/workspaces/${enc(workspaceId)}`

export interface BrandInput {
  name: string
  slug: string
  color: string
  description: string
  timezone: string
  default_language: Locale
  status?: 'active' | 'archived'
  guidelines: string
  ai_settings: AISettings
  publishing_rules: PublishingRules
  approval_policy: ApprovalPolicy
}

export interface WebsiteInput {
  name: string
  url: string
  cms_type: CmsType
}

export interface RoleInput {
  key?: string
  name: string
  description: string
  permissions: string[]
}

export interface MemberPatch {
  role_id?: string
  all_brands?: boolean
  brand_ids?: string[]
  status?: 'active' | 'suspended'
}

export interface InvitationInput {
  email: string
  role_id: string
  all_brands: boolean
  brand_ids: string[]
}

export interface ApiKeyInput {
  name: string
  scopes: string[]
  /** Omit for all brands. */
  brand_ids?: string[]
  is_ai_agent: boolean
  expires_in_days?: number
}

export interface WorkspacePatch {
  name?: string
  timezone?: string
  locale?: Locale
  currency?: string
}

/** Typed wrappers for every Phase 1 endpoint. All paths are relative to /api/v1. */
export const remainingKeysSchema = z.object({
  revoke_token: z.string(),
  api_keys: z.array(
    z.object({
      id: z.string(),
      name: z.string(),
      prefix: z.string(),
      workspace_name: z.string(),
      created_at: z.string(),
      last_used_at: z.string().nullish(),
      expires_at: z.string().nullish(),
    }),
  ),
})
export type RemainingKeys = z.infer<typeof remainingKeysSchema>

export const api = {
  auth: {
    config: () => apiData('/auth/config', authConfigSchema),
    login: (body: { email: string; password: string }) => apiData('/auth/login', loginResultSchema, { method: 'POST', body }),
    verifyMfa: (body: { code: string } | { recovery_code: string }) =>
      apiData('/auth/mfa/verify', userEnvelopeSchema, { method: 'POST', body }),
    logout: () => apiVoid('/auth/logout', { method: 'POST' }),
    /** Always answers 202, whether or not the address has an account; the next step is in the e-mail. */
    register: (body: { email: string }) => apiVoid('/auth/register', { method: 'POST', body }),
    /** The address a sign-up link is for; reading it does not use the link up. */
    lookupRegistration: (token: string) => apiData('/auth/register/lookup', z.object({ email: z.string() }), { query: { token } }),
    verifyRegistration: (body: { token: string; password: string; display_name: string; workspace_name: string }) =>
      apiData('/auth/register/verify', userEnvelopeSchema, { method: 'POST', body }),
    forgotPassword: (body: { email: string }) => apiVoid('/auth/password/forgot', { method: 'POST', body }),
    /** Answers with the API keys that still work, when there are any. */
    resetPassword: (body: { token: string; password: string }) => apiDataOrNothing('/auth/password/reset', remainingKeysSchema, { method: 'POST', body }),
    revokeKeysAfterReset: (body: { revoke_token: string; key_ids: string[] }) => apiVoid('/auth/password/reset/revoke-keys', { method: 'POST', body }),
    googleStartUrl: (redirect: string) => `/api/v1/auth/google/start?redirect=${enc(redirect)}&timezone=${enc(browserTimeZone())}`,
  },
  invitations: {
    lookup: (token: string) => apiData('/invitations/lookup', invitationLookupSchema, { query: { token } }),
    accept: (body: { token: string; display_name?: string; password?: string }) =>
      apiData('/invitations/accept', acceptInvitationResultSchema, { method: 'POST', body }),
  },
  me: {
    get: () => apiData('/me', meSchema),
    update: (body: { display_name?: string; locale?: Locale; timezone?: string }) =>
      apiData('/me', userEnvelopeSchema, { method: 'PATCH', body }),
    changePassword: (body: { current_password: string; new_password: string }) =>
      apiVoid('/me/password', { method: 'POST', body }),
    sessions: () => apiData('/me/sessions', sessionListSchema),
    revokeSession: (sessionId: string) => apiVoid(`/me/sessions/${enc(sessionId)}`, { method: 'DELETE' }),
    revokeOtherSessions: () => apiData('/me/sessions/revoke-others', revokedCountSchema, { method: 'POST' }),
    // One-time secrets: never send an Idempotency-Key (the backend refuses to replay them).
    setupTotp: () => apiData('/me/2fa/setup', totpSetupSchema, { method: 'POST' }),
    enableTotp: (body: { code: string }) => apiData('/me/2fa/enable', recoveryCodesSchema, { method: 'POST', body }),
    disableTotp: (body: { code: string; password?: string }) => apiVoid('/me/2fa/disable', { method: 'POST', body }),
    regenerateRecoveryCodes: (body: { code: string }) =>
      apiData('/me/2fa/recovery-codes', recoveryCodesSchema, { method: 'POST', body }),
  },
  permissions: () => apiData('/permissions', permissionListSchema),
  workspaces: {
    list: () => apiData('/workspaces', workspaceListSchema),
    create: (body: { name: string; slug?: string; timezone?: string }) =>
      apiData('/workspaces', workspaceSchema, { method: 'POST', body, idempotencyKey: newIdempotencyKey() }),
    get: (workspaceId: string) => apiData(ws(workspaceId), workspaceDetailSchema),
    update: (workspaceId: string, body: WorkspacePatch) => apiData(ws(workspaceId), workspaceSchema, { method: 'PATCH', body }),
  },
  brands: {
    list: (workspaceId: string) => apiData(`${ws(workspaceId)}/brands`, brandListSchema),
    get: (workspaceId: string, brandId: string) => apiData(`${ws(workspaceId)}/brands/${enc(brandId)}`, brandSchema),
    create: (workspaceId: string, body: BrandInput) =>
      apiData(`${ws(workspaceId)}/brands`, brandSchema, { method: 'POST', body, idempotencyKey: newIdempotencyKey() }),
    update: (workspaceId: string, brandId: string, body: Partial<BrandInput>) =>
      apiData(`${ws(workspaceId)}/brands/${enc(brandId)}`, brandSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, brandId: string) => apiVoid(`${ws(workspaceId)}/brands/${enc(brandId)}`, { method: 'DELETE' }),
  },
  websites: {
    list: (workspaceId: string, brandId: string) => apiData(`${ws(workspaceId)}/brands/${enc(brandId)}/websites`, websiteListSchema),
    create: (workspaceId: string, brandId: string, body: WebsiteInput) =>
      apiData(`${ws(workspaceId)}/brands/${enc(brandId)}/websites`, websiteSchema, { method: 'POST', body }),
    update: (workspaceId: string, brandId: string, websiteId: string, body: WebsiteInput) =>
      apiData(`${ws(workspaceId)}/brands/${enc(brandId)}/websites/${enc(websiteId)}`, websiteSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, brandId: string, websiteId: string) =>
      apiVoid(`${ws(workspaceId)}/brands/${enc(brandId)}/websites/${enc(websiteId)}`, { method: 'DELETE' }),
  },
  members: {
    list: (workspaceId: string) => apiData(`${ws(workspaceId)}/members`, memberListSchema),
    update: (workspaceId: string, memberId: string, body: MemberPatch) =>
      apiDataOrNothing(`${ws(workspaceId)}/members/${enc(memberId)}`, memberChangeSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, memberId: string) => apiVoid(`${ws(workspaceId)}/members/${enc(memberId)}`, { method: 'DELETE' }),
  },
  invitations_admin: {
    list: (workspaceId: string) => apiData(`${ws(workspaceId)}/invitations`, invitationListSchema),
    create: (workspaceId: string, body: InvitationInput) =>
      apiData(`${ws(workspaceId)}/invitations`, invitationSchema, { method: 'POST', body }),
    revoke: (workspaceId: string, invitationId: string) =>
      apiVoid(`${ws(workspaceId)}/invitations/${enc(invitationId)}`, { method: 'DELETE' }),
  },
  roles: {
    list: (workspaceId: string) => apiData(`${ws(workspaceId)}/roles`, roleListSchema),
    create: (workspaceId: string, body: RoleInput) => apiData(`${ws(workspaceId)}/roles`, roleSchema, { method: 'POST', body }),
    update: (workspaceId: string, roleId: string, body: RoleInput) =>
      apiData(`${ws(workspaceId)}/roles/${enc(roleId)}`, roleSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, roleId: string) => apiVoid(`${ws(workspaceId)}/roles/${enc(roleId)}`, { method: 'DELETE' }),
  },
  apiKeys: {
    list: (workspaceId: string) => apiData(`${ws(workspaceId)}/api-keys`, apiKeyListSchema),
    // Returns a one-time token: no Idempotency-Key.
    create: (workspaceId: string, body: ApiKeyInput) =>
      apiData(`${ws(workspaceId)}/api-keys`, apiKeyCreatedSchema, { method: 'POST', body }),
    revoke: (workspaceId: string, keyId: string) => apiVoid(`${ws(workspaceId)}/api-keys/${enc(keyId)}`, { method: 'DELETE' }),
  },
  audit: {
    list: (
      workspaceId: string,
      params: { action?: string; cursor?: string | null; limit?: number },
    ): Promise<CursorPage<AuditLog>> =>
      apiPage(`${ws(workspaceId)}/audit-logs`, auditLogListSchema, {
        query: { action: params.action, cursor: params.cursor ?? undefined, limit: params.limit ?? 50 },
      }),
  },
}

export const emptySchema = z.unknown()
