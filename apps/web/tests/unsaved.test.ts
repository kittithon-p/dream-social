import { afterEach, describe, expect, it, vi } from 'vitest'

import { beforeLeaving, leave, losesInput, registerUnsaved, setAsker } from '@/lib/unsaved'

const at = { pathname: '/settings', search: '?tab=profile' }
const url = (path: string) => new URL(path, 'https://app.test')
let clean: (() => void)[] = []
afterEach(() => {
  clean.forEach((undo) => undo())
  clean = []
})

describe('unsaved input', () => {
  it('is asked about only while a form holds something', () => {
    expect(losesInput(null, at)).toBe(false)
    const saved = registerUnsaved({})
    expect(losesInput(null, at)).toBe(true)
    expect(losesInput(url('/calendar'), at)).toBe(true)
    saved()
    expect(losesInput(url('/calendar'), at)).toBe(false)
  })

  it('knows where a form stays on the page', () => {
    clean = [registerUnsaved({ keptOn: '/settings' })]
    expect(losesInput(url('/settings?tab=security'), at)).toBe(false)
    expect(losesInput(url('/team?tab=profile'), at)).toBe(true)
    // Another post opens under the same path.
    clean.push(registerUnsaved({}))
    expect(losesInput(url('/settings?tab=security'), at)).toBe(true)
    expect(losesInput(url('/settings?tab=profile#main-content'), at)).toBe(false)
  })

  it('asks before a step and not a second time once agreed', () => {
    vi.useFakeTimers()
    const go = vi.fn()
    const ask = vi.fn()
    clean = [setAsker(ask)]
    beforeLeaving(go)
    expect([go.mock.calls.length, ask.mock.calls.length]).toEqual([1, 0])
    clean.push(registerUnsaved({}))
    beforeLeaving(go)
    expect([go.mock.calls.length, ask.mock.calls.length]).toEqual([1, 1])
    leave(go)
    expect(go).toHaveBeenCalledTimes(2)
    // The router may still load the next page in full, which the browser would ask about.
    vi.advanceTimersByTime(5_000)
    expect(losesInput(null, at)).toBe(false)
    // The page stayed: what is typed there is asked about again.
    vi.advanceTimersByTime(5_000)
    expect(losesInput(null, at)).toBe(true)
    // The next page has forms of its own.
    leave(go)
    clean.pop()?.()
    clean.push(registerUnsaved({}))
    expect(losesInput(null, at)).toBe(true)
    vi.useRealTimers()
  })

  it('keeps asking after a step that leaves the page where it is', () => {
    let step = () => {}
    clean = [setAsker((go) => (step = go)), registerUnsaved({})]
    const other = vi.fn()
    beforeLeaving(other, { inPlace: true })
    step()
    expect(other).toHaveBeenCalledOnce()
    expect(losesInput(url('/dashboard'), at)).toBe(true)
    beforeLeaving(other)
    step()
    expect(losesInput(url('/dashboard'), at)).toBe(false)
    leave(() => {})
    clean.pop()?.()
  })
})
