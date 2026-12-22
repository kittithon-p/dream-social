import type { IntegrationInput, IntegrationType } from '@/lib/api/integrations'

export type IntegrationField = 'name' | 'base_url' | 'admin_api_key' | 'username' | 'app_password' | 'poll_minutes'

export interface FieldSpec {
  name: IntegrationField
  required: boolean
  secret?: boolean
}

/** Inputs each source type takes (mirrors internal/integrations validation). */
export function fieldsFor(type: IntegrationType): FieldSpec[] {
  const name: FieldSpec = { name: 'name', required: true }
  const url = (required: boolean): FieldSpec => ({ name: 'base_url', required })
  switch (type) {
    case 'ghost':
      return [name, url(true), { name: 'admin_api_key', required: true, secret: true }]
    case 'wordpress':
      return [name, url(true), { name: 'username', required: false }, { name: 'app_password', required: false, secret: true }]
    case 'rss':
      return [name, url(true), { name: 'poll_minutes', required: false }]
    default:
      return [name, url(false)]
  }
}

/**
 * Builds the create (or, with `editing`, update) body and lists what is missing. On update, empty credential fields
 * keep the stored ones.
 */
export function buildIntegration(type: IntegrationType, values: Partial<Record<IntegrationField, string>>, editing: boolean): { body: IntegrationInput; missing: IntegrationField[] } {
  const value = (key: IntegrationField) => (values[key] ?? '').trim()
  const missing = fieldsFor(type)
    .filter((field) => field.required && !(editing && field.secret) && !value(field.name))
    .map((field) => field.name)
  // WordPress credentials are optional, but only as a pair.
  if (type === 'wordpress' && Boolean(value('username')) !== Boolean(value('app_password'))) missing.push(value('username') ? 'app_password' : 'username')
  const body: IntegrationInput = { name: value('name') }
  if (value('base_url')) body.base_url = value('base_url')
  if (type === 'ghost' && value('admin_api_key')) body.credentials = { admin_api_key: value('admin_api_key') }
  if (type === 'wordpress' && value('username') && value('app_password')) body.credentials = { username: value('username'), app_password: value('app_password') }
  if (type === 'rss' && value('poll_minutes')) body.config = { poll_minutes: Number(value('poll_minutes')) }
  return { body, missing }
}

/** Signature header the sender must set on webhook calls, per source type. */
export function signatureHeader(type: string): string {
  return type === 'ghost' ? 'X-Ghost-Signature' : 'X-DS-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256>'
}

/** Only http(s) links from third-party content are clickable. */
export function isWebLink(value: string): boolean {
  return /^https?:\/\//i.test(value)
}
