import { beforeEach, describe, expect, it, vi } from 'vitest'

// One request of the server: its headers and cookies, and what React keeps for its length only.
const request = vi.hoisted(() => ({ headers: {} as Record<string, string>, cookies: {} as Record<string, string>, kept: new Map<unknown, unknown>() }))

vi.mock('next/headers', () => ({
  headers: async () => new Headers(request.headers),
  cookies: async () => ({
    has: (name: string) => name in request.cookies,
    get: (name: string) => (name in request.cookies ? { name, value: request.cookies[name] } : undefined),
  }),
}))
vi.mock('react', () => ({
  cache: <T,>(make: () => T) => () => {
    if (!request.kept.has(make)) request.kept.set(make, make())
    return request.kept.get(make) as T
  },
}))

import { setTransport } from '@/lib/api/client'
import { SERVER_READ_LIMIT_MS, serverTransport } from '@/lib/api/server'
import { requestLocale } from '@/lib/server-locale'
import { loadFrame, requestScope } from '@/lib/server/scope'

type Sent = { url: string; method: string; headers: Headers }
const sent: Sent[] = []

const person = (name: string, locale: string, permissions: string[]) => ({
  '/api/v1/me': {
    user: { id: name, email: `${name}@example.com`, display_name: name, locale, timezone: 'Europe/Paris', is_super_admin: false, totp_enabled: false, email_verified: true, created_at: '2026-01-01T00:00:00Z' },
    workspaces: [{ id: `w-${name}`, name, slug: name, timezone: 'Europe/Paris', role_key: 'owner', role_name: 'Owner' }],
  },
  [`/api/v1/workspaces/w-${name}`]: {
    workspace: { id: `w-${name}`, name, slug: name, timezone: 'Europe/Paris', locale: 'en', currency: 'EUR', created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z' },
    access: { role_key: 'owner', role_name: 'Owner', permissions, all_brands: true, brand_ids: [] },
  },
})

const people: Record<string, Record<string, unknown>> = {
  ann: person('ann', 'fr', ['brands.read']),
  bob: person('bob', 'de', []),
}

beforeEach(() => {
  request.headers = {}
  request.cookies = {}
  request.kept.clear()
  sent.length = 0
  setTransport(serverTransport)
  vi.stubGlobal('fetch', vi.fn(async (url: string, init: RequestInit) => {
    const headers = new Headers(init.headers)
    sent.push({ url, method: init.method ?? 'GET', headers })
    const session = headers.get('cookie')?.split('=')[1] ?? ''
    const data = people[session]?.[new URL(url).pathname]
    if (data === undefined) return Response.json({ error: { code: session in people ? 'not_found' : 'unauthenticated' } }, { status: session in people ? 404 : 401 })
    return Response.json({ data })
  }))
})

/** What a browser sends with the page: the session and everything else it holds. */
function visit(session: string, extra: Record<string, string> = {}) {
  request.kept.clear()
  sent.length = 0
  request.cookies = { ds_session: session, ds_csrf: 'token', ...extra }
  request.headers = {
    cookie: Object.entries(request.cookies).map(([name, value]) => `${name}=${value}`).join('; '),
    'x-forwarded-for': '203.0.113.9',
    'user-agent': 'browser',
    accept: 'text/html,application/xhtml+xml',
    'x-timezone': 'Asia/Tokyo',
    authorization: 'Bearer nothing-of-this',
  }
}

describe('the server reading the API for a page', () => {
  it('only reads', async () => {
    visit('ann')
    await expect(serverTransport('/api/v1/me', { method: 'POST' })).rejects.toThrow()
    await expect(serverTransport('/api/v1/me', { method: 'DELETE' })).rejects.toThrow()
    expect(sent).toHaveLength(0)
  })

  it('passes on the session and no other cookie or header of the person', async () => {
    visit('ann')
    await serverTransport('/api/v1/me', { method: 'GET' })
    expect(Object.fromEntries(sent[0]!.headers)).toEqual({ accept: 'application/json', cookie: 'ds_session=ann', 'user-agent': 'browser', 'x-forwarded-for': '203.0.113.9' })
    expect(sent[0]!.url).toBe('http://localhost:8080/api/v1/me')
  })

  it('keeps nothing from one request for the next', async () => {
    visit('ann')
    await serverTransport('/api/v1/me', { method: 'GET' })
    request.headers = {}
    await serverTransport('/api/v1/me', { method: 'GET' })
    expect(sent[1]!.headers.get('cookie')).toBeNull()
    expect(sent[1]!.headers.get('x-forwarded-for')).toBeNull()
  })
})

describe('the scope of a page', () => {
  it('is that of the person asking, and of nobody before them', async () => {
    visit('ann')
    const ann = await requestScope()
    expect(ann).toMatchObject({ workspaceId: 'w-ann', timeZone: 'Europe/Paris', brandId: undefined })
    expect(sent.map((call) => new URL(call.url).pathname)).toContain('/api/v1/workspaces/w-ann/brands')

    visit('bob', { ds_workspace: 'w-ann:all' })
    const bob = await requestScope()
    expect(bob?.workspaceId).toBe('w-bob')
    expect(bob?.me.user.id).toBe('bob')
    // No brands without the permission to read them, and nothing of the workspace named by the cookie.
    expect(sent.map((call) => new URL(call.url).pathname).filter((path) => path.includes('brands') || path.includes('w-ann'))).toEqual([])
    expect(bob?.client.getQueryData(['workspaces', 'w-ann'])).toBeUndefined()
  })

  it('is nothing without a session the API accepts', async () => {
    request.cookies = {}
    expect(await requestScope()).toBeNull()
    expect(sent).toHaveLength(0)
    visit('ended')
    expect(await requestScope()).toBeNull()
  })
})

describe('the language of a page', () => {
  it('is that of the person signed in, then the one chosen before, then the browser’s', async () => {
    visit('ann', { ds_locale: 'th' })
    expect(await requestLocale()).toBe('fr')

    request.kept.clear()
    request.cookies = { ds_locale: 'th' }
    request.headers = { 'accept-language': 'ja' }
    expect(await requestLocale()).toBe('th')

    request.kept.clear()
    request.cookies = {}
    expect(await requestLocale()).toBe('ja')
  })
})

describe('what the server asks for a page', () => {
  const paths = () => sent.map((request) => new URL(request.url).pathname.replace('/api/v1/', ''))

  it('asks the API nothing for the language of a link the router may follow', async () => {
    visit('ann', { ds_locale: 'th' })
    request.headers.accept = '*/*'
    expect(await requestLocale()).toBe('th')
    expect(sent).toHaveLength(0)
  })

  it('leaves the notices to the layout of the app, so that a move between pages does not ask for them', async () => {
    visit('ann')
    await requestScope()
    expect(paths()).toEqual(['me', 'workspaces/w-ann', 'workspaces/w-ann/brands'])
    await loadFrame()
    expect(paths().slice(3)).toEqual(['workspaces/w-ann/notifications'])
  })

  it('has one time limit for all its reads together: an API that never answers delays the page once', async () => {
    const signals: AbortSignal[] = []
    vi.stubGlobal('fetch', vi.fn((_url: string, init: RequestInit) => {
      signals.push(init.signal!)
      return new Promise<Response>((_resolve, reject) => {
        const give = () => reject(init.signal!.reason as Error)
        if (init.signal!.aborted) give()
        else init.signal!.addEventListener('abort', give)
      })
    }))
    visit('ann')
    const started = performance.now()
    expect(await requestScope()).toBeNull()
    await loadFrame()
    await serverTransport('/api/v1/auth/config', { method: 'GET' }).catch(() => {})
    expect(performance.now() - started).toBeLessThan(SERVER_READ_LIMIT_MS + 500)
    expect(new Set(signals).size).toBe(1)
  }, 15_000)
})
