import { NextResponse, type NextRequest } from 'next/server'

import { contentSecurityPolicy } from '@/lib/csp'

const SESSION_COOKIE = 'ds_session'
/** Never sent to /login, but still given the policy: a missing file answers with an HTML page. */
const STATIC_FILE = /\.(?:svg|png|jpg|jpeg|gif|webp|ico|txt)$/
const PUBLIC_PREFIXES = ['/login', '/forgot-password', '/reset-password', '/invite', '/register', '/unsubscribe']
/** Fields of the forms with a password or a code. No page reads them from its address, but older versions could put them there. */
const SECRET_FIELDS = ['password', 'confirm', 'current_password', 'new_password', 'recovery_code']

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
  // The address as the person asked for it, for the layout that sends an ended session to /login.
  const asked = new URLSearchParams(request.nextUrl.search)
  asked.delete('_rsc')
  headers.set('x-ds-path', asked.size > 0 ? `${request.nextUrl.pathname}?${asked}` : request.nextUrl.pathname)
  const pass = () => NextResponse.next({ request: { headers } })

  const { pathname, search } = request.nextUrl
  // An address from the history of the browser would send the secret again with every file of the page.
  const secrets = pathname === '/login/mfa' ? [...SECRET_FIELDS, 'code'] : SECRET_FIELDS
  if (secrets.some((name) => request.nextUrl.searchParams.has(name))) {
    const clean = request.nextUrl.clone()
    for (const name of secrets) clean.searchParams.delete(name)
    return NextResponse.redirect(clean)
  }

  if (PUBLIC_PREFIXES.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`))) return pass()
  if (request.cookies.has(SESSION_COOKIE) || STATIC_FILE.test(pathname)) return pass()

  const url = request.nextUrl.clone()
  url.pathname = '/login'
  url.search = ''
  if (pathname !== '/') url.searchParams.set('next', `${pathname}${search}`)
  return NextResponse.redirect(url)
}

export const config = {
  // Every page and every not-found answer needs the policy, whatever the address ends with. Only the API proxy and
  // Next's own build files are left out.
  matcher: ['/((?!api/|_next/static|_next/image).*)'],
}
