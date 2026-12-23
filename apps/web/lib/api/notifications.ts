import { z } from 'zod'

import { apiData, apiEnvelope } from './client'
import { notificationSchema } from './content-schemas'

/** The kinds of notice, in the order the preferences show them (internal/notify). */
export const NOTIFICATION_KINDS = ['approval_waiting', 'approval_decided', 'post_published', 'post_problem', 'decision_needed', 'account', 'emergency_stop', 'queue', 'budget', 'automation', 'billing', 'security'] as const
export const EMAIL_CHOICES = ['now', 'digest', 'off'] as const
export type EmailChoice = (typeof EMAIL_CHOICES)[number]

const pageSchema = z.object({
  data: z.array(notificationSchema).nullish().transform((value) => value ?? []),
  unread_count: z.number().int().nullish().transform((value) => value ?? 0),
  next_cursor: z.string().nullish().transform((value) => value || null),
})

const channels = z.object({ in_app: z.boolean(), email: z.enum(EMAIL_CHOICES).catch('off') })
export const preferencesSchema = z.object({
  email_enabled: z.boolean().default(true),
  kinds: z.array(channels.extend({ kind: z.string(), locked: z.boolean().default(false) })).nullish().transform((value) => value ?? []),
  digest: z.object({ enabled: z.boolean(), hour: z.number().int().min(0).max(23), timezone: z.string().default(''), locale: z.string().default('') }),
})
export type NotificationPreferences = z.infer<typeof preferencesSchema>
export type KindPreference = NotificationPreferences['kinds'][number]

export interface NoticeFilter {
  unread?: boolean
  kind?: string
  brand_id?: string
}

const ws = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`

export const noticesApi = {
  page: (workspaceId: string, filter: NoticeFilter, before: string | null) =>
    apiEnvelope(`${ws(workspaceId)}/notifications`, pageSchema, { query: { unread: filter.unread ? true : undefined, kind: filter.kind || undefined, brand_id: filter.brand_id, before: before ?? undefined } }),
  preferences: (workspaceId: string) => apiData(`${ws(workspaceId)}/notification-preferences`, preferencesSchema),
  savePreferences: (workspaceId: string, body: { kinds?: { kind: string; in_app: boolean; email: EmailChoice }[]; digest?: { enabled?: boolean; hour?: number } }) =>
    apiData(`${ws(workspaceId)}/notification-preferences`, preferencesSchema, { method: 'PUT', body }),
  /** The link in the daily digest; no sign-in, and nothing changes until this is sent. */
  unsubscribe: (token: string) => apiData('/unsubscribe', z.object({ workspace_name: z.string() }), { method: 'POST', body: { token } }),
}
