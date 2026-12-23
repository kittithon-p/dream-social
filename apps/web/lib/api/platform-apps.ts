import { z } from 'zod'

import { apiData } from './client'

/** The apps registered with each platform, whose keys are entered in the web app (internal/platformapps). */
const text = z.string().nullish().transform((value) => value ?? '')
const optional = z.string().nullish().transform((value) => value ?? null)

const ownSchema = z
  .object({
    client_id: text,
    secret_saved_at: optional,
    version: text,
    config_id: text,
    tiktok_audited: z.boolean().default(false),
    youtube_analytics_approved: z.boolean().default(false),
    accounts: z.number().default(0),
    updated_at: optional,
  })
  .nullish()
  .transform((value) => value ?? null)

export const platformAppSchema = z.object({
  family: z.string(),
  providers: z.array(z.string()).nullish().transform((value) => value ?? []),
  redirect_uris: z.array(z.string()).nullish().transform((value) => value ?? []),
  effective: z.enum(['workspace', 'installation', 'environment', 'none']).catch('none'),
  /** The keys entered at this scope; the secret itself is never sent back. */
  own: ownSchema,
  installation_configured: z.boolean().default(false),
  environment_configured: z.boolean().default(false),
  check: text,
  accounts_on_retired: z.number().default(0),
})
export type PlatformApp = z.infer<typeof platformAppSchema>

const listSchema = z.object({
  can_edit: z.boolean().default(false),
  /** False when the person who runs the installation keeps platform apps to themselves. */
  workspace_apps_allowed: z.boolean().default(true),
  apps: z.array(platformAppSchema).nullish().transform((value) => value ?? []),
})
export type PlatformApps = z.infer<typeof listSchema>

/** reason: why the keys could not be checked now (unreachable, first_connection). */
const savedSchema = z.object({ app: ownSchema, checked: z.boolean().default(false), reason: text, accounts_on_old: z.number().default(0), environment_secret_differs: z.boolean().default(false) })
const removedSchema = z.object({ accounts_on_old: z.number().default(0), accounts_need_reconnect: z.number().default(0) })

export type AppScope = 'workspace' | 'installation'
export interface AppKeys {
  client_id: string
  client_secret?: string
  version?: string
  config_id?: string
  tiktok_audited?: boolean
  youtube_analytics_approved?: boolean
}

const base = (workspaceId: string, scope: AppScope) => (scope === 'installation' ? '/admin/platform-apps' : `/workspaces/${encodeURIComponent(workspaceId)}/platform-apps`)

export const platformAppsKey = (workspaceId: string, scope: AppScope) => ['workspaces', workspaceId, 'platform-apps', scope] as const

export const platformAppsApi = {
  list: (workspaceId: string, scope: AppScope = 'workspace') => apiData(base(workspaceId, scope), listSchema),
  save: (workspaceId: string, scope: AppScope, family: string, body: AppKeys) => apiData(`${base(workspaceId, scope)}/${encodeURIComponent(family)}`, savedSchema, { method: 'PUT', body }),
  /** Without removeKeys, connected accounts keep working; with it the keys are erased and they must connect again. */
  remove: (workspaceId: string, scope: AppScope, family: string, removeKeys: boolean) =>
    apiData(`${base(workspaceId, scope)}/${encodeURIComponent(family)}`, removedSchema, { method: 'DELETE', query: { remove_keys: removeKeys ? 'true' : undefined } }),
}
