import type { AiModel, AiProviderInput, AiProviderType, AiUsageRow } from '@/lib/api/ai'

/** Limits of the server (internal/ai/api.go). */
const MAX_PRICE = 100_000
const MAX_MODEL_NAME_BYTES = 100
export const MAX_MODELS = 50

export interface ModelRow {
  name: string
  input: string
  output: string
  usdThb?: number
}

export const toModelRows = (models: readonly AiModel[]): ModelRow[] =>
  models.map((model) => ({ name: model.name, input: model.input_usd_per_mtok?.toString() ?? '', output: model.output_usd_per_mtok?.toString() ?? '', usdThb: model.usd_thb }))

/** A price left empty stays unknown (the server refuses to spend on it); 0 means free. */
export function toModels(rows: readonly ModelRow[]): { models: AiModel[]; invalid: boolean } {
  let invalid = false
  const price = (value: string) => {
    if (value.trim() === '') return undefined
    const number = Number(value)
    if (!Number.isFinite(number) || number < 0 || number > MAX_PRICE) invalid = true
    return number
  }
  const models = rows
    .filter((row) => row.name.trim() !== '')
    .map((row) => {
      const model: AiModel = { name: row.name.trim() }
      const input = price(row.input)
      const output = price(row.output)
      if (input !== undefined) model.input_usd_per_mtok = input
      if (output !== undefined) model.output_usd_per_mtok = output
      if (row.usdThb !== undefined) model.usd_thb = row.usdThb
      return model
    })
  return { models, invalid }
}

export const needsBaseUrl = (type: AiProviderType) => type === 'openai_compatible' || type === 'local'

/** What the provider form can tell before asking the server, and the field it is in (`model.0`, `input.1`, …). */
export function providerProblem(form: { name: string; rows: readonly ModelRow[]; type: AiProviderType; baseUrl: string; apiKey: string; isNew: boolean }): { problem: 'needNameAndModel' | 'tooLong' | 'badPrice' | 'needBaseUrl' | 'needKey'; field: string } | null {
  if (!form.name.trim()) return { problem: 'needNameAndModel', field: 'name' }
  if (!form.rows.some((row) => row.name.trim())) return { problem: 'needNameAndModel', field: 'model.0' }
  for (const [index, row] of form.rows.entries()) {
    if (!row.name.trim()) continue
    if (new TextEncoder().encode(row.name.trim()).length > MAX_MODEL_NAME_BYTES) return { problem: 'tooLong', field: `model.${index}` }
    for (const column of ['input', 'output'] as const) {
      if (toModels([{ ...row, input: '', output: '', [column]: row[column] }]).invalid) return { problem: 'badPrice', field: `${column}.${index}` }
    }
  }
  if (needsBaseUrl(form.type) && !form.baseUrl.trim()) return { problem: 'needBaseUrl', field: 'baseUrl' }
  if (!needsBaseUrl(form.type) && form.isNew && !form.apiKey.trim()) return { problem: 'needKey', field: 'apiKey' }
  return null
}

// `models` is left out: the server does not say which row it means.
const PROVIDER_DETAILS: Record<string, string> = { name: 'name', base_url: 'baseUrl', api_key: 'apiKey' }

/** The form field a server detail key is about; null when the form has none. */
export const providerDetailField = (key: string): string | null => PROVIDER_DETAILS[key] ?? null

/** An empty key on edit keeps the stored one. */
export function providerBody(input: AiProviderInput & { api_key?: string }): AiProviderInput {
  const { api_key: key, ...rest } = input
  return key ? { ...rest, api_key: key } : rest
}

/** Known spend per brand id; calls without a known price are counted separately. */
export function spendByBrand(rows: readonly AiUsageRow[]): Map<string, { usd: number; unknown: number }> {
  const out = new Map<string, { usd: number; unknown: number }>()
  for (const row of rows) {
    if (!row.brand_id) continue
    const entry = out.get(row.brand_id) ?? { usd: 0, unknown: 0 }
    entry.usd += row.cost_usd ?? 0
    entry.unknown += row.unknown_cost_calls
    out.set(row.brand_id, entry)
  }
  return out
}
