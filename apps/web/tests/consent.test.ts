import { describe, expect, it } from 'vitest'

import type { ConsentWorkspace } from '@/lib/api/oauth'
import { authorizeParams, initialScopes, isSafeRedirect, redirectDestination } from '@/lib/pages/consent'

const option = (scope: string, allowed: boolean, selected: boolean, high: boolean) => ({ scope, requested: true, allowed, default_selected: selected, high_impact: high, reason_code: '' })

describe('consent helpers', () => {
  it('never pre-ticks high-impact or disallowed scopes', () => {
    const workspace = { scopes: [option('social:read', true, true, false), option('social:draft', false, true, false), option('social:publish', true, true, true)] } as ConsentWorkspace
    expect(initialScopes(workspace)).toEqual(['social:read'])
  })

  it('forwards only the OAuth parameters', () => {
    expect(authorizeParams(new URLSearchParams('client_id=c&state=s&next=/x'))).toEqual({ client_id: 'c', state: 's' })
  })

  it('refuses script-like redirect targets and allows native app schemes', () => {
    for (const bad of ['javascript:alert(1)', 'data:text/html,x', 'file:///etc/passwd', 'relative']) expect(isSafeRedirect(bad)).toBe(false)
    for (const good of ['https://client.test/cb', 'http://127.0.0.1:9999/cb', 'cursor://callback']) expect(isSafeRedirect(good)).toBe(true)
    expect(redirectDestination('https://client.test/cb?x=1')).toBe('https://client.test')
    expect(redirectDestination('cursor://anysphere/cb')).toBe('cursor://anysphere')
  })
})
