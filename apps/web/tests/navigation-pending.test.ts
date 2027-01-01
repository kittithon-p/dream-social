import { afterEach, describe, expect, it } from 'vitest'

import { isNavigating, navigationEnded, navigationStarted } from '@/lib/navigation-pending'

const at = (path: string) => new URL(path, 'https://app.test') as unknown as Location

describe('a move to another page', () => {
  afterEach(() => navigationEnded())

  it('is under way when the address is to change', () => {
    navigationStarted('/drafts', 'push', at('/dashboard'))
    expect(isNavigating()).toBe(true)
    navigationEnded()
    navigationStarted('/settings?tab=security', 'replace', at('/settings?tab=profile'))
    expect(isNavigating()).toBe(true)
  })

  it('is not waited for when the person stays where they are', () => {
    navigationStarted('/dashboard', 'push', at('/dashboard'))
    expect(isNavigating()).toBe(false)
    navigationStarted('/social-accounts/abc', 'push', at('/social-accounts'))
    expect(isNavigating()).toBe(false)
    navigationStarted('/posts/new?post=abc', 'replace', at('/posts/new'))
    expect(isNavigating()).toBe(false)
  })

  it('ends when the person goes back to the present page instead', () => {
    navigationStarted('/drafts', 'push', at('/dashboard'))
    navigationStarted('/dashboard', 'push', at('/dashboard'))
    expect(isNavigating()).toBe(false)
  })
})
