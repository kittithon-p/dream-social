export const AUTH_ROUTES = ['/login', '/forgot-password', '/reset-password', '/invite', '/register'] as const

export function isAuthRoute(pathname: string): boolean {
  return AUTH_ROUTES.some((route) => pathname === route || pathname.startsWith(`${route}/`))
}

/** Accepts only same-site absolute paths, so `next` can never redirect off-site. */
export function safeNextPath(value: string | null | undefined, fallback = '/dashboard'): string {
  if (!value) return fallback
  if (!value.startsWith('/') || value.startsWith('//') || value.startsWith('/\\')) return fallback
  if (isAuthRoute(value.split('?')[0] ?? '')) return fallback
  return value
}

export function loginUrl(next: string, reason?: 'expired'): string {
  const params = new URLSearchParams({ next })
  if (reason) params.set('reason', reason)
  return `/login?${params.toString()}`
}

/** Hard navigation to sign-in: also discards every cached query of the previous session. */
export function redirectToLogin(reason?: 'expired'): void {
  if (typeof window === 'undefined') return
  const { pathname, search } = window.location
  if (isAuthRoute(pathname)) return
  hardNavigate(loginUrl(`${pathname}${search}`, reason))
}

/**
 * Full document navigation used when the session ends (sign-out, expiry). A hard reload is intentional:
 * it discards every in-memory query, store and component state that belonged to the previous session.
 */
export function hardNavigate(path: string): void {
  if (typeof window === 'undefined') return
  window.location.assign(path)
}

/** 401 codes that mean the session is gone (as opposed to wrong credentials or codes). */
export const SESSION_LOST_CODES: readonly string[] = ['unauthenticated', 'session_expired']