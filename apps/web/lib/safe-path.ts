/**
 * The one check for a path that came from outside (the ?next= parameter, a notification link). Returns the
 * normalised same-site path, or null. A string test is not enough: browsers drop tabs and newlines from URLs
 * and treat "\" like "/", and "/..//host" normalises to "//host".
 */
const BASE = 'https://app.invalid'

const FORBIDDEN = /[\u0000-\u001f\u007f\\]/

export function hasForbiddenCharacters(value: string): boolean {
  return FORBIDDEN.test(value)
}

export function safePath(value: string | null | undefined): string | null {
  if (!value || !value.startsWith('/') || value.startsWith('//') || hasForbiddenCharacters(value)) return null
  let url: URL
  try {
    url = new URL(value, BASE)
  } catch {
    return null
  }
  if (url.origin !== BASE || url.pathname.startsWith('//')) return null
  return `${url.pathname}${url.search}${url.hash}`
}
