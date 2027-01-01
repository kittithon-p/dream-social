import { afterEach, describe, expect, it, vi } from 'vitest'

import { ALL_BRANDS, encodeWorkspaceChoice, parseChoices, readCookie, resolveBrandSelection, resolveWorkspaceId, takeOverStored, writeCookie } from '@/lib/choices'

const jar = (values: Record<string, string>) => (name: string) => values[name]

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the choices kept in cookies', () => {
  it('reads back the workspace, the brand and the width of the menu', () => {
    expect(parseChoices(jar({ ds_workspace: encodeWorkspaceChoice('w1', 'b1'), ds_sidebar: '1' }))).toEqual({ workspaceId: 'w1', brandId: 'b1', sidebarCollapsed: true })
    expect(parseChoices(jar({}))).toEqual({ workspaceId: null, brandId: ALL_BRANDS, sidebarCollapsed: false })
    expect(parseChoices(jar({ ds_workspace: encodeWorkspaceChoice(null, 'b1') }))).toMatchObject({ workspaceId: null, brandId: 'b1' })
  })

  it('takes nothing from a value that is not an id', () => {
    expect(parseChoices(jar({ ds_workspace: '<script>:b1' }))).toMatchObject({ workspaceId: null, brandId: ALL_BRANDS })
    expect(parseChoices(jar({ ds_workspace: 'w1:../x' }))).toMatchObject({ workspaceId: 'w1', brandId: ALL_BRANDS })
    expect(parseChoices(jar({ ds_sidebar: 'yes' })).sidebarCollapsed).toBe(false)
  })

  it('falls back when the choice is no longer there to make', () => {
    expect(resolveWorkspaceId('gone', [{ id: 'w1' }, { id: 'w2' }])).toBe('w1')
    expect(resolveWorkspaceId('w2', [{ id: 'w1' }, { id: 'w2' }])).toBe('w2')
    expect(resolveWorkspaceId('w2', [])).toBeNull()
    expect(resolveBrandSelection('gone', [{ id: 'b1' }])).toBe(ALL_BRANDS)
    expect(resolveBrandSelection('b1', [{ id: 'b1' }])).toBe('b1')
  })

  it('writes a cookie that the server gets with the next page', () => {
    const written: string[] = []
    vi.stubGlobal('window', { location: { protocol: 'https:' } })
    vi.stubGlobal('document', { set cookie(value: string) { written.push(value) }, get cookie() { return 'a=1; ds_workspace=w1:all' } })
    writeCookie('ds_sidebar', '1')
    expect(written[0]).toBe('ds_sidebar=1; Path=/; Max-Age=31536000; SameSite=Lax; Secure')
    expect(readCookie('ds_workspace')).toBe('w1:all')
    expect(readCookie('workspace')).toBeUndefined()
  })

  it('takes over once what the browser kept before', () => {
    const stored = new Map([['dream-social:ui', JSON.stringify({ state: { sidebarCollapsed: true }, version: 1 })], ['broken', '{']])
    vi.stubGlobal('window', { localStorage: { getItem: (key: string) => stored.get(key) ?? null, removeItem: (key: string) => stored.delete(key) } })
    expect(takeOverStored('dream-social:ui')).toEqual({ sidebarCollapsed: true })
    expect(takeOverStored('dream-social:ui')).toBeNull()
    expect(takeOverStored('broken')).toBeNull()
  })
})
