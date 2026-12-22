import { describe, expect, it } from 'vitest'

import {
  accessState,
  AI_AGENT_FORBIDDEN_SCOPES,
  canAccessBrand,
  grantablePermissions,
  groupPermissions,
  hasAllPermissions,
  hasAnyPermission,
  hasPermission,
  PERMISSIONS,
  selectableScopes,
} from '@/lib/permissions'

const editor = { permissions: ['workspace.read', 'brands.read', 'posts.draft', 'posts.approve'], all_brands: false, brand_ids: ['b1'] }

describe('permission helpers', () => {
  it('checks single, any and all permissions', () => {
    expect(hasPermission(editor, 'brands.read')).toBe(true)
    expect(hasPermission(editor, 'brands.manage')).toBe(false)
    expect(hasPermission(null, 'brands.read')).toBe(false)
    expect(hasAnyPermission(editor, ['brands.manage', 'posts.draft'])).toBe(true)
    expect(hasAllPermissions(editor, ['brands.read', 'brands.manage'])).toBe(false)
    expect(hasAllPermissions(editor, [])).toBe(true)
  })

  it('checks brand scope', () => {
    expect(canAccessBrand(editor, 'b1')).toBe(true)
    expect(canAccessBrand(editor, 'b2')).toBe(false)
    expect(canAccessBrand({ ...editor, all_brands: true }, 'b2')).toBe(true)
  })

  it('only lets callers grant what they hold', () => {
    expect([...grantablePermissions(editor, PERMISSIONS)].sort()).toEqual([...editor.permissions].sort())
  })

  it('never offers approve/publish scopes to AI-agent keys', () => {
    const owner = { permissions: [...PERMISSIONS], all_brands: true, brand_ids: [] }
    const aiScopes = selectableScopes(owner, PERMISSIONS, true)
    for (const scope of AI_AGENT_FORBIDDEN_SCOPES) expect(aiScopes.has(scope)).toBe(false)
    expect(aiScopes.has('posts.draft')).toBe(true)
    expect(selectableScopes(owner, PERMISSIONS, false).has('posts.publish')).toBe(true)
  })

  it('groups the catalog by category in a stable order', () => {
    const groups = groupPermissions([
      { key: 'audit.read', category: 'security' },
      { key: 'brands.read', category: 'brand' },
      { key: 'workspace.read', category: 'workspace' },
      { key: 'brands.manage', category: 'brand' },
      { key: 'x.y', category: 'zzz' },
    ])
    expect(groups.map((group) => group.category)).toEqual(['workspace', 'brand', 'security', 'zzz'])
    expect(groups[1]?.permissions.map((permission) => permission.key)).toEqual(['brands.read', 'brands.manage'])
  })

  it('knows all 30 backend permission keys', () => {
    expect(PERMISSIONS).toHaveLength(30)
    expect(new Set(PERMISSIONS).size).toBe(30)
  })
})

describe('accessState', () => {
  it('says nothing about access until the server has answered', () => {
    expect(accessState({ data: undefined, isError: false })).toBe('loading')
    expect(accessState({ data: undefined, isError: true })).toBe('error')
  })

  it('keeps what is known when a later refetch fails', () => {
    expect(accessState({ data: { access: {} }, isError: true })).toBe('ready')
  })
})
