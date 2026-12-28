import { QueryClient } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { ApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import { fetchMe } from '@/lib/api/hooks'
import { queryKeys } from '@/lib/api/query-keys'
import { isStale, takeOver, unreadable } from '@/lib/api/query-state'
import type { Me } from '@/lib/api/schemas'
import { campaignIsGone } from '@/lib/composer/payload'
import { brandToShow } from '@/lib/pages/social'

const apiError = (status: number) => new ApiError({ code: 'x', status, message: 'x' } as ConstructorParameters<typeof ApiError>[0])

describe('a refresh that failed', () => {
  it('keeps what was loaded, except when the server refuses', () => {
    expect(unreadable({ isError: false, data: undefined, error: null })).toBe(false)
    expect(unreadable({ isError: true, data: undefined, error: apiError(500) })).toBe(true)
    expect(unreadable({ isError: true, data: [], error: apiError(500) })).toBe(false)
    expect(unreadable({ isError: true, data: [], error: new TypeError('network') })).toBe(false)
    for (const status of [401, 403, 404]) expect(unreadable({ isError: true, data: [], error: apiError(status) })).toBe(true)
  })

  it('is reported only while an older answer is on the page', () => {
    expect(isStale({ status: 'error', data: [], error: apiError(503) })).toBe(true)
    expect(isStale({ status: 'error', data: undefined, error: apiError(503) })).toBe(false)
    expect(isStale({ status: 'error', data: [], error: apiError(404) })).toBe(false)
    expect(isStale({ status: 'success', data: [], error: null })).toBe(false)
  })
})

describe('the answer of a save', () => {
  it('is not covered by a refresh that was read before it', async () => {
    const client = new QueryClient(), key = ['workspaces', 'w'], below = ['workspaces', 'w', 'posts']
    client.setQueryData(key, 'old')
    let answer: (value: string) => void = () => undefined, rest: (value: string) => void = () => undefined
    void client.fetchQuery({ queryKey: key, queryFn: () => new Promise<string>((resolve) => { answer = resolve }) }).catch(() => undefined)
    const posts = client.fetchQuery({ queryKey: below, queryFn: () => new Promise<string>((resolve) => { rest = resolve }) })
    await takeOver(client, key, 'saved')
    answer('old')
    rest('posts')
    await new Promise((resolve) => setTimeout(resolve, 20))
    expect(client.getQueryData(key)).toBe('saved')
    // Only this answer is stopped, not everything else of the workspace.
    expect(await posts).toBe('posts')
  })
})

describe('the signed-in person', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })
  const me = (id: string) => ({ user: { id }, workspaces: [] }) as unknown as Me

  it('takes everything along when somebody else signs in from another tab', async () => {
    const client = new QueryClient()
    const told = vi.fn()
    vi.stubGlobal('localStorage', { setItem: told })
    client.setQueryData(queryKeys.me, me('a'))
    client.setQueryData(queryKeys.sessions, ['a'])
    client.setQueryData(['workspaces', 'w'], 'a')
    vi.spyOn(api.me, 'get').mockResolvedValue(me('a'))
    await fetchMe({ client })
    expect(client.getQueryData(['workspaces', 'w'])).toBe('a')
    vi.spyOn(api.me, 'get').mockResolvedValue(me('b'))
    expect((await fetchMe({ client })).user.id).toBe('b')
    expect(client.getQueryData(['workspaces', 'w'])).toBeUndefined()
    expect(client.getQueryData(queryKeys.sessions)).toBeUndefined()
    expect(client.getQueryData(queryKeys.me)).toBeDefined()
    expect(told).toHaveBeenLastCalledWith('dream-social:session', 'b')
  })
})

describe('campaignIsGone', () => {
  const loaded = { isSuccess: true, isFetching: false, data: [{ id: 'one' }] }
  it('is certain only after the campaigns were read', () => {
    expect(campaignIsGone('two', loaded)).toBe(true)
    expect(campaignIsGone('one', loaded)).toBe(false)
    expect(campaignIsGone('', loaded)).toBe(false)
    expect(campaignIsGone('two', { ...loaded, isFetching: true })).toBe(false)
    expect(campaignIsGone('two', { isSuccess: false, isFetching: false })).toBe(false)
  })
})

describe('brandToShow', () => {
  it('leaves a list that shows the new account alone, and otherwise goes where the account is', () => {
    expect(brandToShow('all', ['b'])).toBeNull()
    expect(brandToShow('a', ['a', 'b'])).toBeNull()
    expect(brandToShow('a', ['b', 'b'])).toBe('b')
    expect(brandToShow('a', ['b', 'c'])).toBe('all')
  })
})
