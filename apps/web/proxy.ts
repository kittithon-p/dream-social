import { NextResponse, type NextRequest } from 'next/server'

const SESSION_COOKIE = 'ds_session'
const PUBLIC_PREFIXES = ['/login', '/forgot-password', '/reset-password', '/invite', '/register']

/**
 * Cheap first line of defence: send visitors without a session cookie to /login before rendering
 * the app. The cookie is HttpOnly and validated by the API; the client-side guard (GET /me) handles
 * expired or revoked sessions.
 */
export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl
  if (PUBLIC_PREFIXES.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`))) {
    return NextResponse.next()
  }
  if (request.cookies.has(SESSION_COOKIE)) return NextResponse.next()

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
