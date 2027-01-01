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
})
