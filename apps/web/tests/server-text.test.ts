import { describe, expect, it } from 'vitest'

import { ApiError, errorFromResponse } from '@/lib/api/client'
import { errorMessage } from '@/lib/errors'
import { formatMessage } from '@/lib/i18n/message'
import { codeText, issueText, statusReasonText, violationText } from '@/lib/i18n/server-text'

import { enDict, thDict } from './dicts'

describe('server codes', () => {
  it('fills a rule violation from its params in both languages', () => {
    const violation = { code: 'min_interval', params: { minutes: 120 } }
    expect(violationText(violation, enDict)).toContain('120 minutes')
    expect(violationText(violation, thDict)).toContain('120')
    // Without its params the code is shown rather than a sentence with holes.
    expect(violationText({ code: 'min_interval' }, enDict)).toBe('min_interval')
  })

  // The other copy may be planned for later, so the sentence must not claim it was posted in the past.
  it('words a repeat as posted or planned on either side of the time', () => {
    const text = violationText({ code: 'duplicate_content', params: { days: 30 } }, enDict)
    expect(text).toContain('30 days')
    expect(text).toContain('posted or planned')
    expect(text).toContain('before or after')
    expect(enDict.series.reasons.duplicate_content).toContain('posted or planned')
  })

  it('explains capability issues per platform and falls back to the message', () => {
    const text = issueText({ code: 'capability_not_supported', params: { platform: 'instagram', capability: 'text' } }, enDict)
    expect(text).toBe(enDict.capabilityReasons['instagram.text'])
    expect(issueText({ code: 'something_new', message: 'English from the server' }, thDict)).toBe('English from the server')
  })

  it('prefers the status reason code over the stored sentence', () => {
    expect(statusReasonText({ status_reason_code: 'retrying', status_reason_params: { attempt: 1, max: 5 }, status_reason: 'old' }, enDict)).toContain('1')
    expect(statusReasonText({ status_reason_code: null, status_reason: 'old' }, enDict)).toBe('old')
    expect(statusReasonText({}, enDict)).toBeNull()
  })

  it('translates an API error with its params', () => {
    const error = errorFromResponse(409, { error: { code: 'invalid_state', message: 'dev', params: { reason: 'job_running' } } }, new Headers())
    expect(error.params).toEqual({ reason: 'job_running' })
    expect(errorMessage(error, enDict)).toBe('This publishing job is running right now.')
    expect(errorMessage(new ApiError({ code: 'no_such_code', status: 400, message: 'server text' }), enDict)).toBe('server text')
    expect(codeText(enDict.errors.codes, 'toString', {}, enDict)).toBeNull()
  })

  it('words an answer that did not come from the API', () => {
    expect(errorMessage(errorFromResponse(502, null, new Headers()), thDict)).toBe(thDict.errors.network)
    expect(errorMessage(errorFromResponse(413, null, new Headers()), enDict)).toBe('Something went wrong. Please try again. (HTTP 413)')
  })

  it('keeps a plain date on the same day in every zone', () => {
    expect(formatMessage('{date, date}', { date: '2026-12-31' }, 'en-GB', 'America/Los_Angeles')).toContain('31')
    expect(formatMessage('{at, datetime}', { at: '2026-12-31T23:30:00Z' }, 'en-GB', 'Asia/Bangkok')).toContain('2027')
  })
})
