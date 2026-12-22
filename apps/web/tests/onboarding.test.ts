import { describe, expect, it } from 'vitest'

import { setupProgress } from '@/lib/pages/onboarding'

describe('setupProgress', () => {
  it('asks for a brand, then an account, then a post, then to publish it', () => {
    expect(setupProgress({ brands: 0, accounts: 0, posts: 0, published: 0 }).next).toBe('brand')
    expect(setupProgress({ brands: 1, accounts: 0, posts: 0, published: 0 }).next).toBe('account')
    expect(setupProgress({ brands: 1, accounts: 1, posts: 0, published: 0 }).next).toBe('post')
    expect(setupProgress({ brands: 1, accounts: 1, posts: 1, published: 0 }).next).toBe('publish')
    expect(setupProgress({ brands: 1, accounts: 1, posts: 1, published: 1 }).next).toBeNull()
  })
})
