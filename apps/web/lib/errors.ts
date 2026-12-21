import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'

import { isApiError } from '@/lib/api/client'
import { format, type Dictionary } from '@/lib/i18n'

type ErrorCode = keyof Dictionary['errors']['codes']

function isKnownCode(dict: Dictionary, code: string): code is ErrorCode {
  return Object.prototype.hasOwnProperty.call(dict.errors.codes, code)
}

/** User-facing message for any thrown value, translated when the backend code is known. */
export function errorMessage(error: unknown, dict: Dictionary): string {
  if (isApiError(error)) {
    if (error.code === 'rate_limited' && error.retryAfter !== null && error.retryAfter > 0) {
      return format(dict.errors.rateLimitedSeconds, { seconds: error.retryAfter })
    }
    if (isKnownCode(dict, error.code)) return dict.errors.codes[error.code]
    return error.message || dict.errors.generic
  }
  return dict.errors.generic
}

export function requestIdOf(error: unknown): string | null {
  return isApiError(error) ? error.requestId : null
}

/**
 * Maps 422 `details` onto react-hook-form fields. Keys use request JSON names (dotted for nested
 * objects), which match the form field paths. Returns the detail keys that did not match a field so
 * the caller can show them in a form-level alert.
 */
export function applyFieldErrors<T extends FieldValues>(
  error: unknown,
  setError: UseFormSetError<T>,
  fields: readonly string[],
): { applied: boolean; unmatched: Record<string, string> } {
  const unmatched: Record<string, string> = {}
  if (!isApiError(error) || error.status !== 422) return { applied: false, unmatched }
  let applied = false
  let first = true
  for (const [key, message] of Object.entries(error.details)) {
    if (fields.includes(key)) {
      setError(key as Path<T>, { type: 'server', message }, { shouldFocus: first })
      applied = true
      first = false
    } else {
      unmatched[key] = message
    }
  }
  return { applied, unmatched }
}
