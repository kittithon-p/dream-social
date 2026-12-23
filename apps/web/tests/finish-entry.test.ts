import { describe, expect, it } from 'vitest'

import { finishEntry } from '@/lib/pages/social'

const page = { external_account_id: '1', possibly_same_as: null }
const maybe = { external_account_id: '2', possibly_same_as: { account_id: 'a1' } }

describe('finishEntry', () => {
  it('sends a new page with its brand', () => {
    expect(finishEntry(page, 'b1', undefined)).toEqual({ external_account_id: '1', brand_id: 'b1' })
  })

  it('waits for an answer about a page that may be one connected earlier', () => {
    expect(finishEntry(maybe, 'b1', undefined)).toBeNull()
    expect(finishEntry(maybe, 'b1', 'same')).toEqual({ external_account_id: '2', brand_id: 'b1', replaces_account_id: 'a1' })
    expect(finishEntry(maybe, 'b1', 'separate')).toEqual({ external_account_id: '2', brand_id: 'b1', separate: true })
  })
})
