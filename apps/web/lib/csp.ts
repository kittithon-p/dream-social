/**
 * Content-Security-Policy of the web app. Scripts need the per-request nonce; there is no 'unsafe-inline' for
 * them. Styles keep it, because brand colours and UI libraries set style attributes.
 *
 * Media previews and uploads go to the file storage: the local driver is same-origin, S3-compatible storage is
 * on another host that the web app does not know, so any https origin is allowed for those unless the operator
 * lists the storage origins in CSP_MEDIA_ORIGINS (needed for plain http storage such as a local MinIO).
 */
export function mediaSources(value: string | undefined): string {
  const origins = (value ?? '')
    .split(/[\s,]+/)
    .flatMap((entry) => {
      try {
        const url = new URL(entry)
        // Only an origin: nothing that could add a directive or a wildcard.
        return url.protocol === 'https:' || url.protocol === 'http:' ? [url.origin] : []
      } catch {
        return []
      }
    })
  return origins.length > 0 ? origins.join(' ') : 'https:'
}

export function contentSecurityPolicy(nonce: string, options: { dev: boolean; mediaOrigins?: string }): string {
  const media = mediaSources(options.mediaOrigins)
  return [
    "default-src 'self'",
    // React's development build needs eval; production does not.
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${options.dev ? " 'unsafe-eval'" : ''}`,
    "style-src 'self' 'unsafe-inline'",
    // Images also come from article pages and platform avatars.
    `img-src 'self' data: blob: https:${media === 'https:' ? '' : ` ${media}`}`,
    `media-src 'self' blob: ${media}`,
    `connect-src 'self' ${media}${options.dev ? ' ws:' : ''}`,
    "font-src 'self'",
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join('; ')
}
