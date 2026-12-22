import { NextResponse, type NextRequest } from 'next/server'

import { contentSecurityPolicy } from '@/lib/csp'

const SESSION_COOKIE = 'ds_session'
const PUBLIC_PREFIXES = ['/login', '/forgot-password', '/reset-password', '/invite', '/register']

/**
 * Two jobs: a fresh CSP nonce for every page, and a cheap first line of defence that sends visitors without a
 * session cookie to /login before rendering the app. The cookie is HttpOnly and validated by the API; the
 * client-side guard (GET /me) handles expired or revoked sessions.
 */
export function proxy(request: NextRequest) {
  const nonce = btoa(crypto.randomUUID())
  const policy = contentSecurityPolicy(nonce, { dev: process.env.NODE_ENV === 'development', mediaOrigins: process.env.CSP_MEDIA_ORIGINS })
  const response = route(request, nonce, policy)
  response.headers.set('Content-Security-Policy', policy)
  return response
}

function route(request: NextRequest, nonce: string, policy: string): NextResponse {
  // Next reads the nonce for its own scripts from the request's policy header; the layout reads x-nonce.
  const headers = new Headers(request.headers)
  headers.set('x-nonce', nonce)
  headers.set('Content-Security-Policy', policy)
  const pass = () => NextResponse.next({ request: { headers } })

  const { pathname, search } = request.nextUrl
  if (PUBLIC_PREFIXES.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`))) return pass()
  if (request.cookies.has(SESSION_COOKIE)) return pass()

  const url = request.nextUrl.clone()
  url.pathname = '/login'
  url.search = ''
  if (pathname !== '/') url.searchParams.set('next', `${pathname}${search}`)
  return NextResponse.redirect(url)
}

export const config = {
  matcher: [
    // Everything except the API proxy, Next internals and static files.
    '/((?!api/|_next/static|_next/image|favicon.ico|icon.svg|robots.txt|.*\\.(?:svg|png|jpg|jpeg|gif|webp|ico|txt)$).*)',
  ],
}
