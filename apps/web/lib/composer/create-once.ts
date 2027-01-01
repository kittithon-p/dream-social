import { isApiError, newIdempotencyKey } from '@/lib/api/client'

/** A first save whose answer never came: the server may have made the draft. */
export interface Unanswered<B, S> {
  key: string
  body: B
  snapshot: S
}

/** Whether a failed create may still have made the draft. A refusal of the session or of the rate says nothing about an earlier try. */
function mayHaveBeenMade(error: unknown): boolean {
  if (!isApiError(error) || error.status < 400 || error.status >= 500) return true
  return [401, 403, 429].includes(error.status) || error.code === 'idempotency_in_progress'
}

/**
 * Makes the draft of a new post once. After a lost answer the same request goes again under the same key, which the
 * server answers with the draft it made; `sent` is what that draft holds, so that what was typed since can be saved to it.
 */
export async function createOnce<B, S, R>(
  held: { current: Unanswered<B, S> | null },
  next: { body: B; snapshot: S },
  create: (body: B, key: string) => Promise<R>,
): Promise<{ result: R; sent: S }> {
  const first = held.current ?? { key: newIdempotencyKey(), ...next }
  held.current = first
  try {
    return { result: await create(first.body, first.key), sent: first.snapshot }
  } catch (error) {
    if (!mayHaveBeenMade(error)) held.current = null
    throw error
  }
}
