import { describe, expect, it } from 'vitest'

import { loginUrl, safeNextPath, sameEmail } from '@/lib/auth-redirect'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { ApiError } from '@/lib/api/client'
import { enDict as en } from './dicts'
import { thDict as th } from './dicts'

describe('sameEmail', () => {
  it('ignores case and spaces around the address', () => {
    expect(sameEmail(' A@Example.com', 'a@example.com')).toBe(true)
    expect(sameEmail('a@example.com', 'b@example.com')).toBe(false)
  })
})

describe('safeNextPath', () => {
  it('accepts same-site paths', () => {
    expect(safeNextPath('/brands/123?tab=ai')).toBe('/brands/123?tab=ai')
  })

  it('returns to an invitation after signing in', () => {
    expect(safeNextPath('/invite?token=abc')).toBe('/invite?token=abc')
  })

  it('rejects open redirects and auth loops', () => {
    expect(safeNextPath('https://evil.example')).toBe('/dashboard')
    expect(safeNextPath('//evil.example')).toBe('/dashboard')
    expect(safeNextPath('/\\evil.example')).toBe('/dashboard')
    expect(safeNextPath('/login?next=/x')).toBe('/dashboard')
    expect(safeNextPath('/invite')).toBe('/dashboard')
    expect(safeNextPath('/invite/x?token=abc')).toBe('/dashboard')
    expect(safeNextPath('//evil.example/invite?token=abc')).toBe('/dashboard')
    expect(safeNextPath(null)).toBe('/dashboard')
  })

  it('builds login URLs', () => {
    expect(loginUrl('/team?tab=roles', 'expired')).toBe('/login?next=%2Fteam%3Ftab%3Droles&reason=expired')
  })
})

describe('errorMessage', () => {
  it('translates known codes and falls back to the server message', () => {
    expect(errorMessage(new ApiError({ code: 'last_owner', status: 409, message: 'x' }), th)).toBe(th.errors.codes.last_owner)
    expect(errorMessage(new ApiError({ code: 'something_new', status: 409, message: 'Server says' }), en)).toBe('Server says')
    expect(errorMessage(new Error('boom'), en)).toBe(en.errors.generic)
  })

  it('includes Retry-After seconds for rate limits', () => {
    expect(errorMessage(new ApiError({ code: 'rate_limited', status: 429, message: 'x', retryAfter: 30 }), en)).toBe(
      'Too many requests. Wait 30 seconds and try again.',
    )
  })
})

describe('applyFieldErrors', () => {
  it('maps 422 details to known fields and reports the rest', () => {
    const calls: Array<[string, string]> = []
    const setError = ((name: string, error: { message?: string }) => calls.push([name, error.message ?? ''])) as never
    const error = new ApiError({
      code: 'validation_failed',
      status: 422,
      message: 'invalid',
      details: { slug: 'already used', 'approval_policy.levels': 'must be 0-5', mystery: 'x' },
    })
    const result = applyFieldErrors(error, setError, ['slug', 'approval_policy.levels'], en)
    expect(result.applied).toBe(true)
    expect(calls).toEqual([
      ['slug', 'already used'],
      ['approval_policy.levels', 'must be 0-5'],
    ])
    expect(result.unmatched).toEqual({ mystery: 'x' })
  })

  it('ignores non-422 errors', () => {
    const result = applyFieldErrors(new ApiError({ code: 'forbidden', status: 403, message: 'x' }), (() => undefined) as never, ['slug'], en)
    expect(result.applied).toBe(false)
  })
})
