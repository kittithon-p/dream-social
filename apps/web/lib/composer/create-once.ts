import { isApiError, newIdempotencyKey } from '@/lib/api/client'

/** A first save whose answer never came: the server may have made the draft. */
export interface Unanswered<B, S> {
  key: string
  body: B
  snapshot: S
  sentAt: number
}

/** How long a request may take to finish. A key still taken after that belongs to one that was cut off, and stays taken for a day. */
const IN_PROGRESS_LIMIT_MS = 2 * 60_000

/**
 * Whether the same key is worth another try after this failure. The server keeps a refusal under the key and repeats it,
 * except one it answers before it looks at the key: of the session, of the request's origin or of the rate.
 */
function keepKey(error: unknown, age: number): boolean {
  if (!isApiError(error) || error.status < 400 || error.status >= 500) return true
  if (error.code === 'idempotency_in_progress') return age <= IN_PROGRESS_LIMIT_MS
  return error.status === 401 || error.status === 429 || error.code === 'csrf_failed' || error.code === 'origin_mismatch'
}

/**
 * Makes the draft of a new post once. After a lost answer the same request goes again under the same key, which the
 * server answers with the draft it made; `sent` is what that draft holds, so that what was typed since can be saved to it.
 */
export async function createOnce<B, S, R>(
  held: { current: Unanswered<B, S> | null },
  next: { body: B; snapshot: S },
  create: (body: B, key: string) => Promise<R>,
  now: () => number = Date.now,
): Promise<{ result: R; sent: S }> {
  const first = held.current ?? { key: newIdempotencyKey(), sentAt: now(), ...next }
  held.current = first
  try {
    return { result: await create(first.body, first.key), sent: first.snapshot }
  } catch (error) {
    if (!keepKey(error, now() - first.sentAt)) held.current = null
    throw error
  }
}
