import 'server-only'
import { headers } from 'next/headers'

import { setTransport, type Transport } from './client'

/** Longer than this and the page is sent without the answer; the browser then asks for it as it always did. */
export const SERVER_READ_TIMEOUT_MS = 3000
export const SESSION_COOKIE = 'ds_session'

/** The visitor's session cookie as it arrived, and no other: the server only reads. */
function sessionCookie(header: string | null): string | null {
  for (const part of (header ?? '').split(';')) {
    const pair = part.trim()
    if (pair.startsWith(`${SESSION_COOKIE}=`)) return pair
  }
  return null
}

/**
 * Reads the API for the person whose request this is, while their page is drawn. Everything about that person is taken
 * from the request each time and nothing is kept here, so one request can never answer with another's data. The time
 * zone header of the browser is left out: the server's own zone would be the wrong one.
 */
export const serverTransport: Transport = async (url, init) => {
  if ((init.method ?? 'GET') !== 'GET') throw new Error('The server only reads the API.')
  const incoming = await headers()
  const outgoing = new Headers({ Accept: 'application/json' })
  const session = sessionCookie(incoming.get('cookie'))
  if (session) outgoing.set('Cookie', session)
  for (const name of ['X-Forwarded-For', 'User-Agent']) {
    const value = incoming.get(name)
    if (value) outgoing.set(name, value)
  }
  const origin = (process.env.API_ORIGIN ?? 'http://localhost:8080').replace(/\/+$/, '')
  return fetch(`${origin}${url}`, {
    method: 'GET',
    headers: outgoing,
    cache: 'no-store',
    redirect: 'error',
    signal: AbortSignal.timeout(SERVER_READ_TIMEOUT_MS),
  })
}

setTransport(serverTransport)
