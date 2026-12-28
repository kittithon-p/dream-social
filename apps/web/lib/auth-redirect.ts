import { safePath } from '@/lib/safe-path'
import { releaseUnsaved } from '@/lib/unsaved'

export const AUTH_ROUTES = ['/login', '/forgot-password', '/reset-password', '/invite', '/register'] as const

export function isAuthRoute(pathname: string): boolean {
  return AUTH_ROUTES.some((route) => pathname === route || pathname.startsWith(`${route}/`))
}

/** An invitation is opened again after signing in; the other sign-in pages would only lead round in a circle. */
function isInvitation(path: string): boolean {
  const url = new URL(path, 'https://app.invalid')
  return url.pathname === '/invite' && Boolean(url.searchParams.get('token'))
}

/** Accepts only same-site absolute paths, so `next` can never redirect off-site. */
export function safeNextPath(value: string | null | undefined, fallback = '/dashboard'): string {
  const path = safePath(value)
  if (!path || (isAuthRoute(path.split(/[?#]/)[0] ?? '') && !isInvitation(path))) return fallback
  return path
}

export function loginUrl(next: string, reason?: 'expired' | 'invite_mfa'): string {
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
  releaseUnsaved()
  window.location.assign(path)
}

/** 401 codes that mean the session is gone (as opposed to wrong credentials or codes). */
export const SESSION_LOST_CODES: readonly string[] = ['unauthenticated', 'session_expired']

/** Addresses are compared without case, as the server stores them. */
export function sameEmail(a: string, b: string): boolean {
  return a.trim().toLowerCase() === b.trim().toLowerCase()
}
