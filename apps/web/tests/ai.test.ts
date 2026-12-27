import { describe, expect, it } from 'vitest'

import type { AiUsageRow } from '@/lib/api/ai'
import { providerBody, spendByBrand, toModels } from '@/lib/pages/ai'

describe('AI helpers', () => {
  it('keeps an empty price unknown and 0 free', () => {
    expect(toModels([{ name: ' m ', input: '', output: '0' }, { name: '', input: '1', output: '1' }])).toEqual({ models: [{ name: 'm', output_usd_per_mtok: 0 }], invalid: false })
    expect(toModels([{ name: 'm', input: '-1', output: '' }]).invalid).toBe(true)
    expect(toModels([{ name: 'm', input: '100000', output: '' }]).invalid).toBe(false)
    expect(toModels([{ name: 'm', input: '', output: '100001' }]).invalid).toBe(true)
  })

  it('sends a key only when one was typed', () => {
    expect(providerBody({ name: 'a', api_key: '' })).toEqual({ name: 'a' })
    expect(providerBody({ name: 'a', api_key: 'k' })).toEqual({ name: 'a', api_key: 'k' })
  })

  it('adds up known cost per brand and counts unknown calls', () => {
    const row = (brand: string | null, cost: number | null, unknown: number) => ({ brand_id: brand, cost_usd: cost, unknown_cost_calls: unknown }) as AiUsageRow
    expect([...spendByBrand([row('a', 1.5, 0), row('a', null, 2), row(null, 3, 0)])]).toEqual([['a', { usd: 1.5, unknown: 2 }]])
  })
})
