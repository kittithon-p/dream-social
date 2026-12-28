import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'

import { isApiError } from '@/lib/api/client'
import { format, type Dictionary } from '@/lib/i18n'
import { fieldText } from '@/lib/i18n/field-text'
import { codeText } from '@/lib/i18n/server-text'

/** What went wrong in one sentence, for places that show the reasons of refused fields themselves. */
export function errorHeadline(error: unknown, dict: Dictionary): string {
  if (isApiError(error)) {
    if (error.code === 'rate_limited' && error.retryAfter !== null && error.retryAfter > 0) {
      return format(dict.errors.rateLimitedSeconds, { seconds: error.retryAfter })
    }
    const translated = codeText(dict.errors.codes, error.code, error.params, dict)
    if (translated) return translated
    // An answer that did not come from the API, as from a proxy while the server restarts.
    if (error.code.startsWith('http_')) return error.status >= 502 && error.status <= 504 ? dict.errors.network : `${dict.errors.generic} (${error.message})`
    return error.message || dict.errors.generic
  }
  return dict.errors.generic
}

/** User-facing message for any thrown value, with the reasons why fields were refused. */
export function errorMessage(error: unknown, dict: Dictionary): string {
  const reasons = isApiError(error) && error.status === 422 ? Object.values(error.details).map((detail) => fieldText(detail, dict)) : []
  // The general sentence for a reason the web does not know adds nothing.
  return [errorHeadline(error, dict), ...new Set(reasons.filter((reason) => reason !== dict.errors.fields.invalid))].join(' ')
}

/** Splits 422 details into those of a form's own fields and the rest, for forms that are not react-hook-form. */
export function splitDetails(error: unknown, fieldOf: (key: string) => string | null, dict: Dictionary): { fields: Record<string, string>; other: string[] } {
  const fields: Record<string, string> = {}
  const other: string[] = []
  if (isApiError(error) && error.status === 422) {
    for (const [key, detail] of Object.entries(error.details)) {
      const message = fieldText(detail, dict)
      const field = fieldOf(key)
      if (field) fields[field] ??= message
      else other.push(message)
    }
  }
  return { fields, other }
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
  dict: Dictionary,
): { applied: boolean; unmatched: Record<string, string> } {
  const unmatched: Record<string, string> = {}
  if (!isApiError(error) || error.status !== 422) return { applied: false, unmatched }
  let applied = false
  let first = true
  for (const [key, detail] of Object.entries(error.details)) {
    const message = fieldText(detail, dict)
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
