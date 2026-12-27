import { describe, expect, it } from 'vitest'

import { mcpAddress } from '../lib/pages/mcp'
import { atHandle, reconnectBrandId } from '../lib/pages/social'

const brands = [{ id: 'first', status: 'active' }, { id: 'coffee', status: 'active' }, { id: 'old', status: 'archived' }]
const account = { provider: 'x', status: 'needs_reconnect', brand_id: 'coffee' }

describe('reconnecting an account', () => {
  it('starts for the brand of the account', () => {
    expect(reconnectBrandId(account, brands)).toBe('coffee')
    expect(reconnectBrandId({ ...account, status: 'error' }, brands)).toBe('coffee')
    expect(reconnectBrandId({ ...account, status: 'active', app: { retired: true } }, brands)).toBe('coffee')
  })

  it('is not offered for a healthy, archived-brand or test account', () => {
    expect(reconnectBrandId({ ...account, status: 'active' }, brands)).toBeNull()
    expect(reconnectBrandId({ ...account, brand_id: 'old' }, brands)).toBeNull()
    expect(reconnectBrandId({ ...account, brand_id: 'unseen' }, brands)).toBeNull()
    expect(reconnectBrandId({ ...account, provider: 'mock' }, brands)).toBeNull()
  })
})

it('shows one @ before a username', () => {
  expect(atHandle('@shop')).toBe('@shop')
  expect(atHandle('shop')).toBe('@shop')
})

it('takes the MCP address only from a usable metadata document', () => {
  expect(mcpAddress({ resource: 'https://social.example.com/mcp' })).toBe('https://social.example.com/mcp')
  for (const document of [null, 'text', {}, { resource: 1 }, { resource: 'javascript:alert(1)' }, { resource: 'not a url' }]) expect(mcpAddress(document)).toBeNull()
})
