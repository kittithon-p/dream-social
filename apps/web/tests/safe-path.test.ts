import { describe, expect, it } from 'vitest'

import { safeNextPath } from '@/lib/auth-redirect'
import { isSafeRedirect } from '@/lib/pages/consent'
import { internalPath } from '@/lib/pages/notifications'
import { safePath } from '@/lib/safe-path'

// As the values arrive after URLSearchParams has decoded them (%09 is already a tab).
const TRICKS = [
  '//evil.example',
  '///evil.example',
  '/\t/evil.example',
  '/\n/evil.example',
  '/\r/evil.example',
  '/\u0000/evil.example',
  '\t//evil.example',
  '/\\evil.example',
  '/\\/evil.example',
  '\\/evil.example',
  '/..//evil.example',
  '/.//evil.example',
  '/brands/..//evil.example',
  '/%2e%2e//evil.example',
  'https://evil.example',
  'HTTPS:evil.example',
  'javascript:alert(1)',
  'evil.example',
  ' /dashboard',
]

describe('paths from outside', () => {
  it.each(TRICKS)('never leaves the site for %j', (value) => {
    for (const result of [safePath(value), internalPath(value)]) {
      if (result !== null) expect(new URL(result, 'https://app.example').origin).toBe('https://app.example')
      expect(result).toBeNull()
    }
    expect(safeNextPath(value)).toBe('/dashboard')
  })

  it('reads the same trick from a real query string', () => {
    expect(safeNextPath(new URLSearchParams('next=/%09/evil.example').get('next'))).toBe('/dashboard')
    expect(safeNextPath(new URLSearchParams('next=/%5Cevil.example').get('next'))).toBe('/dashboard')
  })

  it('keeps ordinary paths, normalised', () => {
    expect(safePath('/brands/1?tab=ai#x')).toBe('/brands/1?tab=ai#x')
    expect(safePath('/a/../b?u=https://other.example')).toBe('/b?u=https://other.example')
    expect(safePath('/%2F%2Fevil.example')).toBe('/%2F%2Fevil.example') // stays a path
    expect(safeNextPath('/x/../login')).toBe('/dashboard')
  })

  it('refuses control characters in an app redirect', () => {
    expect(isSafeRedirect('java\tscript:alert(1)')).toBe(false)
    expect(isSafeRedirect('https://client.example\\@evil.example')).toBe(false)
  })
})
