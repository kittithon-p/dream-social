import { describe, expect, it } from 'vitest'

import type { QueueItem, SocialAccount } from '@/lib/api/content-schemas'
import { needsResendConfirmation } from '@/components/posts/post-labels'
import { byTokenExpiry, monthRange, nextScheduled, unhealthyAccounts } from '@/lib/pages/dashboard'
import { internalPath } from '@/lib/pages/notifications'
import { buildContentInput, emptyComposerState } from '@/lib/composer/payload'
import { isDirectProvider, isSafeAuthorizeUrl, missingFields } from '@/lib/pages/social'

describe('internalPath', () => {
  it('follows only paths inside the app', () => {
    expect(internalPath('/posts/1')).toBe('/posts/1')
    for (const bad of ['//evil.test', 'https://evil.test', '/\\evil.test', 'javascript:alert(1)', '', null]) expect(internalPath(bad)).toBeNull()
  })
})

describe('isSafeAuthorizeUrl', () => {
  it('accepts https only', () => {
    expect(isSafeAuthorizeUrl('https://platform.test/oauth')).toBe(true)
    for (const bad of ['http://platform.test', 'javascript:alert(1)', '/relative']) expect(isSafeAuthorizeUrl(bad)).toBe(false)
  })
})

describe('dashboard helpers', () => {
  it('computes Bangkok month bounds in UTC, across the year end', () => {
    expect(monthRange(new Date('2026-12-22T03:00:00Z'), 'Asia/Bangkok')).toEqual({ from: '2026-11-30T17:00:00Z', to: '2026-12-31T17:00:00Z' })
  })

  it('picks the earliest upcoming item that is not paused', () => {
    const item = (id: string, at: string, status = 'SCHEDULED') => ({ target_id: id, scheduled_at: at, status }) as QueueItem
    const next = nextScheduled([item('past', '2026-12-21T00:00:00Z'), item('paused', '2026-12-23T00:00:00Z', 'PAUSED'), item('b', '2026-12-25T00:00:00Z'), item('a', '2026-12-24T00:00:00Z')], new Date('2026-12-22T00:00:00Z'))
    expect(next?.target_id).toBe('a')
  })

  it('reports unhealthy accounts and orders token expiry', () => {
    const account = (id: string, status: string, expires: string | null) => ({ id, status, provider_available: true, credential: expires ? { expires_at: expires } : null }) as unknown as SocialAccount
    const accounts = [account('a', 'active', '2027-02-01T00:00:00Z'), account('b', 'needs_reconnect', '2027-01-01T00:00:00Z'), account('c', 'active', null)]
    expect(unhealthyAccounts(accounts).map((entry) => entry.id)).toEqual(['b'])
    expect(byTokenExpiry(accounts).map((entry) => entry.account.id)).toEqual(['b', 'a'])
  })
})

describe('needsResendConfirmation', () => {
  it('matches only unknown targets with that code', () => {
    expect(needsResendConfirmation({ status: 'UNKNOWN', last_error_code: 'resend_needs_confirmation' })).toBe(true)
    expect(needsResendConfirmation({ status: 'UNKNOWN', last_error_code: 'timeout' })).toBe(false)
    expect(needsResendConfirmation({ status: 'FAILED', last_error_code: 'resend_needs_confirmation' })).toBe(false)
  })
})

describe('direct connect', () => {
  it('requires every mandatory field but not the optional server', () => {
    expect(missingFields('bluesky', { handle: 'a.test', app_password: ' ' })).toEqual(['app_password'])
    expect(missingFields('mastodon', { instance: 'social.test' })).toEqual([])
    expect(isDirectProvider('threads')).toBe(false)
  })
})

describe('target options', () => {
  it('keeps the board and other options when building the request', () => {
    const state = { ...emptyComposerState('b'), accountIds: ['p'], targetOptions: { p: { board_id: 'x1', title: 'kept' } } }
    const body = buildContentInput(state, { accounts: [{ id: 'p', provider: 'pinterest' }], timeZone: 'Asia/Bangkok', mode: 'create' })
    expect(body.targets?.[0]?.options).toEqual({ board_id: 'x1', title: 'kept' })
  })
})
