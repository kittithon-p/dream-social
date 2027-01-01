import { SHEET_FIELDS, type IntegrationConfig, type IntegrationInput, type IntegrationType, type SheetField } from '@/lib/api/integrations'

export type IntegrationField = 'name' | 'base_url' | 'admin_api_key' | 'username' | 'app_password' | 'poll_minutes' | 'spreadsheet_id' | 'range' | 'service_account'

export interface FieldSpec {
  name: IntegrationField
  required: boolean
  secret?: boolean
  multiline?: boolean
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
    case 'google_sheets':
      return [name, { name: 'spreadsheet_id', required: true }, { name: 'range', required: false }, { name: 'service_account', required: true, secret: true, multiline: true }, { name: 'poll_minutes', required: false }]
    default:
      return [name, url(false)]
  }
}

/**
 * Builds the create (or, with `editing`, update) body and lists what is missing. On update, empty credential fields
 * keep the stored ones.
 */
export function buildIntegration(type: IntegrationType, values: Partial<Record<IntegrationField, string>>, editing: boolean, sheet: IntegrationConfig = {}): { body: IntegrationInput; missing: IntegrationField[] } {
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
  // An emptied interval goes back to the default, which the server takes from a config without one.
  if (type === 'rss' && value('poll_minutes')) body.config = { poll_minutes: Number(value('poll_minutes')) }
  else if (type === 'rss' && editing && sheet.poll_minutes !== undefined) body.config = {}
  if (type === 'google_sheets') {
    if (value('service_account')) body.credentials = { service_account: value('service_account') }
    // The server replaces the whole config, so what this form does not edit (the column mapping) is sent back.
    const { poll_minutes: _, ...rest } = sheet
    body.config = {
      ...rest,
      spreadsheet_id: value('spreadsheet_id'),
      range: value('range'),
      ...(value('poll_minutes') ? { poll_minutes: Number(value('poll_minutes')) } : {}),
    }
  }
  return { body, missing }
}

/** The form field a server detail key is about; null when the form has none. */
export function integrationDetailField(type: IntegrationType, key: string): IntegrationField | null {
  if (key === 'credentials') return ({ ghost: 'admin_api_key', wordpress: 'app_password', google_sheets: 'service_account' } as const)[type as string] ?? null
  const name = key.replace(/^config\./, '')
  return fieldsFor(type).find((field) => field.name === name)?.name ?? null
}

/** Signature header the sender must set on webhook calls, per source type. */
export function signatureHeader(type: string): string {
  return type === 'ghost' ? 'X-Ghost-Signature' : 'X-DS-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256>'
}

/** An address the server takes for a webhook: https, a host, and no user name or password in it. */
export function isHttpsUrl(value: string): boolean {
  if (!/^https:\/\/[^/?#\\]/i.test(value.trim()) || !URL.canParse(value.trim())) return false
  const { username, password } = new URL(value.trim())
  return username === '' && password === ''
}

/** Only http(s) links from third-party content are clickable. */
export function isWebLink(value: string): boolean {
  return /^https?:\/\//i.test(value)
}

/** Only the parts of a stored config that are sent back on update. */
export function sheetConfig(config: Record<string, unknown>): IntegrationConfig {
  const out: IntegrationConfig = {}
  if (typeof config.spreadsheet_id === 'string') out.spreadsheet_id = config.spreadsheet_id
  if (typeof config.range === 'string') out.range = config.range
  if (typeof config.poll_minutes === 'number') out.poll_minutes = config.poll_minutes
  if (config.columns && typeof config.columns === 'object') out.columns = config.columns as IntegrationConfig['columns']
  if (Array.isArray(config.account_ids)) out.account_ids = config.account_ids.filter((id): id is string => typeof id === 'string')
  return out
}

const GUESSES: Record<SheetField, RegExp> = {
  key: /^(key|id|no\.?|รหัส|ลำดับ)$/i,
  title: /^(title|headline|subject|หัวข้อ|ชื่อ)$/i,
  text: /^(text|body|content|caption|description|ข้อความ|เนื้อหา|รายละเอียด)$/i,
  url: /^(url|link|ลิงก์)$/i,
  tags: /^(tags?|แท็ก)$/i,
  expires_at: /^(expires?(_at)?|expiry|deadline|วันหมดอายุ|หมดเขต)$/i,
  image_url: /^(image(_url)?|picture|รูป|รูปภาพ)$/i,
}

/** The stored mapping where its header still exists, else a header whose name says what it is. */
export function guessColumns(headers: readonly string[], stored: IntegrationConfig['columns'] = {}): Partial<Record<SheetField, string>> {
  const out: Partial<Record<SheetField, string>> = {}
  for (const field of SHEET_FIELDS) {
    const kept = stored[field]
    const found = kept && headers.includes(kept) ? kept : headers.find((header) => GUESSES[field].test(header.trim()))
    if (found) out[field] = found
  }
  return out
}
