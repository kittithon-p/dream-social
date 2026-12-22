import type { AiModel, AiProviderInput, AiProviderType, AiUsageRow } from '@/lib/api/ai'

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
    if (!Number.isFinite(number) || number < 0) invalid = true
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
