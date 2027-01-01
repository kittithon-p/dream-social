import { describe, expect, it } from 'vitest'

import { ApiError } from '@/lib/api/client'
import { createOnce, type Unanswered } from '@/lib/composer/create-once'

const lost = new ApiError({ code: 'network_error', status: 0, message: 'Network request failed' })

/** A server that makes one draft per idempotency key, as the API does. */
function server() {
  const drafts = new Map<string, string>()
  let loseAnswer = false
  return {
    drafts,
    loseNextAnswer: () => (loseAnswer = true),
    create: async (body: string, key: string) => {
      if (!drafts.has(key)) drafts.set(key, body)
      if (loseAnswer) {
        loseAnswer = false
        throw lost
      }
      return drafts.get(key)
    },
  }
}

describe('the first save of a new post', () => {
  it('makes one draft when its answer was lost and the person saves again, also after typing on', async () => {
    const api = server()
    const held: { current: Unanswered<string, string> | null } = { current: null }
    api.loseNextAnswer()
    await expect(createOnce(held, { body: 'Hello', snapshot: 'Hello' }, api.create)).rejects.toBe(lost)
    const again = await createOnce(held, { body: 'Hello world', snapshot: 'Hello world' }, api.create)
    expect([...api.drafts.values()]).toEqual(['Hello'])
    // What the draft holds, so that the rest is saved to it.
    expect(again).toEqual({ result: 'Hello', sent: 'Hello' })
  })

  it('sends the new content under a new key once the server refused the old one', async () => {
    const held: { current: Unanswered<string, string> | null } = { current: null }
    const keys: string[] = []
    const refuse = async (_body: string, key: string): Promise<string> => {
      keys.push(key)
      throw new ApiError({ code: 'validation_failed', status: 422, message: 'no' })
    }
    await expect(createOnce(held, { body: 'a', snapshot: 'a' }, refuse)).rejects.toThrow()
    await expect(createOnce(held, { body: 'b', snapshot: 'b' }, refuse)).rejects.toThrow()
    expect(keys[0]).not.toBe(keys[1])
  })

  /** Answers every try with `error` and reports the keys that were used. */
  async function tries(error: ApiError, times: number[]) {
    const held: { current: Unanswered<string, string> | null } = { current: null }
    const keys: string[] = []
    for (const at of times) {
      const refuse = async (_body: string, key: string): Promise<string> => {
        keys.push(key)
        throw keys.length === 1 ? lost : error
      }
      await expect(createOnce(held, { body: 'a', snapshot: 'a' }, refuse, () => at)).rejects.toThrow()
    }
    return keys
  }

  const answer = (status: number, code: string) => new ApiError({ status, code, message: code })

  it('drops the key on a refusal the server keeps under it', async () => {
    const keys = await tries(answer(403, 'forbidden'), [0, 1000, 2000])
    expect(keys[1]).toBe(keys[0])
    expect(keys[2]).not.toBe(keys[0])
  })

  it.each([
    [403, 'csrf_failed'],
    [403, 'origin_mismatch'],
    [401, 'unauthenticated'],
    [429, 'rate_limited'],
  ])('keeps the key after %i %s, which is answered before the key is looked at', async (status, code) => {
    const keys = await tries(answer(status, code), [0, 1000, 600_000])
    expect(new Set(keys).size).toBe(1)
  })

  it('waits two minutes for a request that is still being processed, then gives its key up', async () => {
    const keys = await tries(answer(409, 'idempotency_in_progress'), [0, 60_000, 121_000, 122_000])
    expect(keys.slice(0, 3)).toEqual([keys[0], keys[0], keys[0]])
    expect(keys[3]).not.toBe(keys[0])
  })
})
