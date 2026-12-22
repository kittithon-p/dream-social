import { describe, expect, it } from 'vitest'

import { contentSecurityPolicy, mediaSources } from '@/lib/csp'

const directive = (policy: string, name: string) => policy.split('; ').find((entry) => entry.startsWith(`${name} `)) ?? ''

describe('content security policy', () => {
  const production = contentSecurityPolicy('abc', { dev: false })

  it('allows scripts only by nonce, without inline or eval', () => {
    expect(directive(production, 'script-src')).toBe("script-src 'self' 'nonce-abc' 'strict-dynamic'")
    expect(directive(production, 'frame-ancestors')).toContain("'none'")
    expect(directive(production, 'object-src')).toContain("'none'")
    expect(directive(contentSecurityPolicy('abc', { dev: true }), 'script-src')).toContain("'unsafe-eval'")
  })

  it('narrows storage to the listed origins and ignores anything that is not an origin', () => {
    expect(mediaSources(undefined)).toBe('https:')
    expect(mediaSources("http://localhost:9000, https://cdn.example/path *; script-src 'unsafe-inline'")).toBe('http://localhost:9000 https://cdn.example')
    expect(directive(contentSecurityPolicy('n', { dev: false, mediaOrigins: 'http://minio:9000' }), 'connect-src')).toBe("connect-src 'self' http://minio:9000")
  })
})
