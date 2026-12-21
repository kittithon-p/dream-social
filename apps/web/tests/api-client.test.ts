import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { z } from 'zod'

import { ApiError, apiData, apiPage, apiVoid, buildUrl, CSRF_HEADER, errorFromResponse, readCookie } from '@/lib/api/client'

type FetchArgs = [input: string, init: RequestInit]

function jsonResponse(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  return new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  })
}

function mockFetch(response: Response) {
  const fn = vi.fn<(...args: FetchArgs) => Promise<Response>>().mockResolvedValue(response)
  vi.stubGlobal('fetch', fn)
  return fn
}

function setCookie(value: string) {
  vi.stubGlobal('document', { cookie: value })
}

function headersOf(fn: ReturnType<typeof mockFetch>): Headers {
  const init = fn.mock.calls[0]?.[1]
  return new Headers(init?.headers)
}

beforeEach(() => {
  setCookie('')
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('readCookie', () => {
  it('reads and decodes a cookie by exact name', () => {
    expect(readCookie('ds_csrf', 'a=1; ds_csrf=abc%3D%3D; ds_csrf_old=zzz')).toBe('abc==')
  })

  it('returns null when absent or when there is no document', () => {
    expect(readCookie('ds_csrf', 'other=1')).toBeNull()
    vi.stubGlobal('document', undefined)
    expect(readCookie('ds_csrf')).toBeNull()
  })
})

describe('buildUrl', () => {
  it('prefixes /api/v1 and drops empty query values', () => {
    expect(buildUrl('/workspaces/w1/audit-logs', { action: 'brand.', cursor: undefined, limit: 50, empty: '' })).toBe(
      '/api/v1/workspaces/w1/audit-logs?action=brand.&limit=50',
    )
  })
})

describe('CSRF header', () => {
  it('sends X-CSRF-Token from the ds_csrf cookie on unsafe methods', async () => {
    setCookie('ds_session=hidden; ds_csrf=token-123')
    const fetchMock = mockFetch(jsonResponse(200, { data: { ok: true } }))
    await apiData('/brands', z.object({ ok: z.boolean() }), { method: 'POST', body: { name: 'x' } })
    const headers = headersOf(fetchMock)
    expect(headers.get(CSRF_HEADER)).toBe('token-123')
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(fetchMock.mock.calls[0]?.[1].credentials).toBe('same-origin')
    expect(fetchMock.mock.calls[0]?.[1].body).toBe(JSON.stringify({ name: 'x' }))
  })

  it.each(['PATCH', 'PUT', 'DELETE'] as const)('sends the header on %s', async (method) => {
    setCookie('ds_csrf=t')
    const fetchMock = mockFetch(new Response(null, { status: 204 }))
    await apiVoid('/x', { method })
    expect(headersOf(fetchMock).get(CSRF_HEADER)).toBe('t')
  })

  it('never sends the header on GET', async () => {
    setCookie('ds_csrf=token-123')
    const fetchMock = mockFetch(jsonResponse(200, { data: [] }))
    await apiData('/brands', z.array(z.unknown()))
    expect(headersOf(fetchMock).has(CSRF_HEADER)).toBe(false)
  })

  it('omits the header when no ds_csrf cookie exists (signed-out flows)', async () => {
    const fetchMock = mockFetch(jsonResponse(200, { data: { mfa_required: false } }))
    await apiData('/auth/login', z.object({ mfa_required: z.boolean() }), { method: 'POST', body: {} })
    expect(headersOf(fetchMock).has(CSRF_HEADER)).toBe(false)
  })

  it('adds Idempotency-Key only when provided', async () => {
    const fetchMock = mockFetch(jsonResponse(201, { data: {} }))
    await apiData('/workspaces', z.object({}), { method: 'POST', body: {}, idempotencyKey: 'key-12345678' })
    expect(headersOf(fetchMock).get('Idempotency-Key')).toBe('key-12345678')
  })
})

describe('error handling', () => {
  it('maps the error envelope to a typed ApiError', async () => {
    mockFetch(
      jsonResponse(422, {
        error: { code: 'validation_failed', message: 'invalid', details: { slug: 'taken', 'publishing_rules.min_interval_minutes': 'must be 0-10080' } },
        request_id: 'req-1',
      }),
    )
    const error = await apiData('/brands', z.unknown(), { method: 'POST', body: {} }).catch((caught: unknown) => caught)
    expect(error).toBeInstanceOf(ApiError)
    const apiError = error as ApiError
    expect(apiError.status).toBe(422)
    expect(apiError.code).toBe('validation_failed')
    expect(apiError.isValidationError).toBe(true)
    expect(apiError.requestId).toBe('req-1')
    expect(apiError.details).toEqual({ slug: 'taken', 'publishing_rules.min_interval_minutes': 'must be 0-10080' })
  })

  it('flags 401 as an auth error and keeps the specific code', async () => {
    mockFetch(jsonResponse(401, { error: { code: 'session_expired', message: 'expired' }, request_id: 'r' }))
    const error = (await apiData('/me', z.unknown()).catch((caught: unknown) => caught)) as ApiError
    expect(error.isAuthError).toBe(true)
    expect(error.code).toBe('session_expired')
  })

  it('parses Retry-After on 429', () => {
    const error = errorFromResponse(429, { error: { code: 'rate_limited', message: 'slow down' }, request_id: 'r' }, new Headers({ 'Retry-After': '17' }))
    expect(error.retryAfter).toBe(17)
  })

  it('handles non-JSON error bodies', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('<html>Bad gateway</html>', { status: 502, headers: { 'X-Request-ID': 'gw-1' } })))
    const error = (await apiData('/me', z.unknown()).catch((caught: unknown) => caught)) as ApiError
    expect(error.status).toBe(502)
    expect(error.code).toBe('http_502')
    expect(error.requestId).toBe('gw-1')
  })

  it('turns network failures into network_error', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    const error = (await apiData('/me', z.unknown()).catch((caught: unknown) => caught)) as ApiError
    expect(error.code).toBe('network_error')
    expect(error.status).toBe(0)
  })

  it('rejects responses that do not match the schema', async () => {
    mockFetch(jsonResponse(200, { data: { id: 42 } }))
    const error = (await apiData('/x', z.object({ id: z.string() })).catch((caught: unknown) => caught)) as ApiError
    expect(error.code).toBe('invalid_response')
  })

  it('rejects a missing data envelope', async () => {
    mockFetch(jsonResponse(200, { id: 'x' }))
    const error = (await apiData('/x', z.unknown()).catch((caught: unknown) => caught)) as ApiError
    expect(error.code).toBe('invalid_response')
  })
})

describe('apiPage', () => {
  it('returns data and the next cursor', async () => {
    mockFetch(jsonResponse(200, { data: [{ id: 'a' }], next_cursor: 'c2' }))
    const page = await apiPage('/audit', z.array(z.object({ id: z.string() })))
    expect(page).toEqual({ data: [{ id: 'a' }], nextCursor: 'c2' })
  })

  it('normalises a null cursor and a null data array', async () => {
    mockFetch(jsonResponse(200, { data: null, next_cursor: null }))
    const page = await apiPage('/audit', z.array(z.unknown()))
    expect(page).toEqual({ data: [], nextCursor: null })
  })
})
