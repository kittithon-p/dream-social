import { z } from 'zod'

/** Arrays from the Go API: treat a JSON null as an empty list. */
function list<T extends z.ZodType>(item: T) {
  return z
    .array(item)
    .nullish()
    .transform((value): z.output<T>[] => value ?? [])
}

const timestamp = z.string().min(1)
const nullableTimestamp = z.string().nullish().transform((value) => value ?? null)
const text = z.string().nullish().transform((value) => value ?? '')

/** An interface language code, or a BCP 47 tag for content. */
export const localeSchema = z.string()
export type Locale = z.infer<typeof localeSchema>

export const userSchema = z.object({
  id: z.string(),
  email: z.string(),
  display_name: text,
  locale: localeSchema.catch('en'),
  timezone: z.string().catch('Asia/Bangkok'),
  is_super_admin: z.boolean(),
  totp_enabled: z.boolean(),
  email_verified: z.boolean(),
  has_password: z.boolean().default(true),
  /** When the current set of recovery codes was made; null when none is left, missing from an older API. */
  recovery_codes_at: z.string().nullish(),
  created_at: timestamp,
})
export type User = z.infer<typeof userSchema>

export const userEnvelopeSchema = z.object({ user: userSchema })

export const meWorkspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  timezone: z.string(),
  role_key: z.string(),
  role_name: z.string(),
})
export type MeWorkspace = z.infer<typeof meWorkspaceSchema>

export const meSchema = z.object({
  user: userSchema,
  workspaces: list(meWorkspaceSchema),
})
export type Me = z.infer<typeof meSchema>

export const authConfigSchema = z.object({
  google_enabled: z.boolean(),
  signup_enabled: z.boolean(),
})
export type AuthConfig = z.infer<typeof authConfigSchema>

export const loginResultSchema = z.object({
  mfa_required: z.boolean(),
  user: userSchema.nullish(),
})
export type LoginResult = z.infer<typeof loginResultSchema>

export const invitationLookupSchema = z.object({
  workspace_name: z.string(),
  email: z.string(),
  role_key: z.string(),
  role_name: z.string(),
  user_exists: z.boolean(),
  expires_at: z.string().nullish(),
})
export type InvitationLookup = z.infer<typeof invitationLookupSchema>

export const acceptInvitationResultSchema = z.object({
  workspace_id: z.string(),
  mfa_required: z.boolean(),
})

export const sessionSchema = z.object({
  id: z.string(),
  auth_method: z.string(),
  user_agent: text,
  ip: text,
  created_at: timestamp,
  last_seen_at: timestamp,
  expires_at: timestamp,
  current: z.boolean(),
})
export type Session = z.infer<typeof sessionSchema>
export const sessionListSchema = list(sessionSchema)

export const revokedCountSchema = z.object({ revoked: z.number().int() })
export const totpSetupSchema = z.object({ secret: z.string().min(1), otpauth_url: z.string().min(1) })
export type TotpSetup = z.infer<typeof totpSetupSchema>
/** The codes are shown this once, so nothing else in the answer may stand in their way: the time is missing while a server is being updated. */
export const recoveryCodesSchema = z.object({ recovery_codes: list(z.string()), recovery_codes_at: z.string().nullish() })
export type RecoveryCodeSet = z.infer<typeof recoveryCodesSchema>

export const permissionSchema = z.object({
  key: z.string(),
  category: z.string(),
  description_en: text,
})
export type Permission = z.infer<typeof permissionSchema>
export const permissionListSchema = list(permissionSchema)

export const workspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  timezone: z.string(),
  locale: z.string(),
  currency: z.string(),
  plan_code: text,
  created_at: timestamp,
  updated_at: timestamp,
})
export type Workspace = z.infer<typeof workspaceSchema>
export const workspaceListSchema = list(workspaceSchema)

export const workspaceAccessSchema = z.object({
  role_key: z.string(),
  role_name: z.string(),
  permissions: list(z.string()),
  all_brands: z.boolean(),
  brand_ids: list(z.string()),
})
export type WorkspaceAccess = z.infer<typeof workspaceAccessSchema>

export const workspaceDetailSchema = z.object({
  workspace: workspaceSchema,
  access: workspaceAccessSchema,
  /** Plans are switched on; only then is there a plan to ask about. */
  plans_enabled: z.boolean().default(false),
  billing_enabled: z.boolean().default(false),
})
export type WorkspaceDetail = z.infer<typeof workspaceDetailSchema>

export const aiSettingsSchema = z.object({
  system_prompt: text,
  tone_of_voice: text,
  target_audience: text,
  forbidden_words: list(z.string()),
  hashtag_rules: text,
  cta_rules: text,
  logo_rules: text,
  content_guidelines: text,
  model: text,
  monthly_budget_usd: z.number().nullish().transform((value) => value ?? 0),
})
export type AISettings = z.infer<typeof aiSettingsSchema>

export const publishingRulesSchema = z.object({
  min_interval_minutes: z.number().int(),
  daily_post_limit: z.number().int(),
  reels_min_lead_minutes: z.number().int(),
  duplicate_check: z.boolean(),
  block_expired_content: z.boolean(),
})
export type PublishingRules = z.infer<typeof publishingRulesSchema>

export const approvalModeSchema = z.enum(['manual', 'automatic', 'risk_based'])
export type ApprovalMode = z.infer<typeof approvalModeSchema>

export const approvalPolicySchema = z.object({
  mode: approvalModeSchema,
  levels: z.number().int(),
  allow_ai_self_approval: z.boolean(),
  require_different_approver: z.boolean().default(false),
  /** What happens to the posts a program sends with an ordinary API key (ADR-023). */
  via_api_key: z.enum(['approve', 'wait']).default('approve'),
})
export type ApprovalPolicy = z.infer<typeof approvalPolicySchema>

export const brandStatusSchema = z.enum(['active', 'archived'])

export const brandSchema = z.object({
  id: z.string(),
  workspace_id: z.string(),
  name: z.string(),
  slug: z.string(),
  color: z.string(),
  description: text,
  timezone: z.string(),
  default_language: z.string(),
  status: brandStatusSchema,
  guidelines: text,
  ai_settings: aiSettingsSchema,
  publishing_rules: publishingRulesSchema,
  approval_policy: approvalPolicySchema,
  created_at: timestamp,
  updated_at: timestamp,
})
export type Brand = z.infer<typeof brandSchema>
export const brandListSchema = list(brandSchema)

export const cmsTypeSchema = z.enum(['none', 'ghost', 'wordpress', 'custom', 'rss'])
export type CmsType = z.infer<typeof cmsTypeSchema>

export const websiteSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  name: z.string(),
  url: z.string(),
  cms_type: z.string(),
  created_at: timestamp,
})
export type Website = z.infer<typeof websiteSchema>
export const websiteListSchema = list(websiteSchema)

export const memberSchema = z.object({
  id: z.string(),
  user_id: z.string(),
  email: z.string(),
  display_name: text,
  role_id: z.string(),
  role_key: z.string(),
  role_name: z.string(),
  all_brands: z.boolean(),
  brand_ids: list(z.string()),
  status: z.enum(['active', 'suspended']),
  totp_enabled: z.boolean(),
  last_login_at: nullableTimestamp,
  created_at: timestamp,
})
export type Member = z.infer<typeof memberSchema>
export const memberListSchema = list(memberSchema)

export const invitationSchema = z.object({
  id: z.string(),
  email: z.string(),
  role_id: z.string(),
  role_key: z.string(),
  role_name: text,
  all_brands: z.boolean(),
  brand_ids: list(z.string()),
  expires_at: timestamp,
  created_at: timestamp,
})
export type Invitation = z.infer<typeof invitationSchema>
export const invitationListSchema = list(invitationSchema)

export const roleSchema = z.object({
  id: z.string(),
  key: z.string(),
  name: z.string(),
  description: text,
  is_system: z.boolean(),
  permissions: list(z.string()),
  // Sent only by a change of the role that cancelled open invitations.
  cancelled_invitations: z.number().optional(),
})
export type Role = z.infer<typeof roleSchema>
/** What a change of a member answers when it cancelled open invitations. */
export const memberChangeSchema = z.object({ cancelled_invitations: z.number() })
export const roleListSchema = list(roleSchema)

/** API key. `brand_ids === null` means the key may act on every brand (it is NOT coerced to []). */
export const apiKeySchema = z.object({
  id: z.string(),
  name: z.string(),
  prefix: z.string(),
  scopes: list(z.string()),
  brand_ids: z.array(z.string()).nullable(),
  is_ai_agent: z.boolean(),
  expires_at: nullableTimestamp,
  last_used_at: nullableTimestamp,
  revoked_at: nullableTimestamp,
  created_at: timestamp,
})
export type ApiKey = z.infer<typeof apiKeySchema>
export const apiKeyListSchema = list(apiKeySchema)

export const apiKeyCreatedSchema = z.object({
  api_key: apiKeySchema,
  token: z.string().min(1),
})
export type ApiKeyCreated = z.infer<typeof apiKeyCreatedSchema>

export const auditLogSchema = z.object({
  id: z.string(),
  action: z.string(),
  actor_type: z.string(),
  actor_email: z.string().nullish().transform((value) => value ?? null),
  actor_name: z.string().nullish().transform((value) => value ?? null),
  actor_key_name: z.string().nullish().transform((value) => value ?? null),
  brand_id: z.string().nullish().transform((value) => value ?? null),
  target_type: text,
  target_id: text,
  ip: text,
  metadata: z.record(z.string(), z.unknown()).nullish().transform((value) => value ?? {}),
  created_at: timestamp,
})
export type AuditLog = z.infer<typeof auditLogSchema>
export const auditLogListSchema = list(auditLogSchema)
