import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { announceSession, watchSession } from '@/lib/session-signal'

/** One browser tab: the storage is shared, the events are its own. */
const stored = new Map<string, string>()
let tab: EventTarget
const event = (type: string, more: object) => tab.dispatchEvent(Object.assign(new Event(type), more))

beforeEach(() => {
  stored.clear()
  tab = new EventTarget()
  vi.stubGlobal('window', tab)
  vi.stubGlobal('localStorage', { getItem: (key: string) => stored.get(key) ?? null, setItem: (key: string, value: string) => stored.set(key, value) })
})
afterEach(() => vi.unstubAllGlobals())

describe('a change of the signed-in person in another tab', () => {
  it('is noticed for a sign-out and for somebody else, not for the same person', () => {
    const changed = vi.fn()
    announceSession('a')
    const stop = watchSession('a', changed)
    event('storage', { key: 'dream-social:session' })
    expect(changed).toHaveBeenCalledTimes(0)
    announceSession(null)
    event('storage', { key: 'dream-social:workspace' })
    expect(changed).toHaveBeenCalledTimes(0)
    event('storage', { key: 'dream-social:session' })
    expect(changed).toHaveBeenCalledTimes(1)
    announceSession('b')
    event('storage', { key: 'dream-social:session' })
    expect(changed).toHaveBeenCalledTimes(2)
    stop()
    event('storage', { key: 'dream-social:session' })
    expect(changed).toHaveBeenCalledTimes(2)
  })

  it('is noticed when the browser brings an old page back', () => {
    const changed = vi.fn()
    announceSession('a')
    watchSession('a', changed)
    announceSession('b')
    event('pageshow', { persisted: false })
    expect(changed).toHaveBeenCalledTimes(0)
    event('pageshow', { persisted: true })
    expect(changed).toHaveBeenCalledTimes(1)
  })

  it('never reloads a browser that blocks storage', () => {
    const blocked = () => {
      throw new Error('blocked')
    }
    vi.stubGlobal('localStorage', { getItem: blocked, setItem: blocked })
    const changed = vi.fn()
    announceSession('a')
    watchSession('a', changed)
    event('pageshow', { persisted: true })
    expect(changed).toHaveBeenCalledTimes(0)
  })
})
