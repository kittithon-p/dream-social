/** The API builds platform authorize URLs; only absolute https destinations are followed. */
export function isSafeAuthorizeUrl(value: string): boolean {
  try {
    return new URL(value).protocol === 'https:'
  } catch {
    return false
  }
}
