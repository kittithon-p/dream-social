import { afterEach, describe, expect, it, vi } from 'vitest'

import { beforeLeaving, leave, lossOnLeaving, registerUnsaved, releaseUnsaved, setAsker, typedInWorkspace } from '@/lib/unsaved'

const at = { pathname: '/settings', search: '?tab=profile' }
const url = (path: string) => new URL(path, 'https://app.test')
let clean: (() => void)[] = []
afterEach(() => {
  clean.forEach((undo) => undo())
  clean = []
})

describe('unsaved input', () => {
  it('is asked about only while a form holds something', () => {
    expect(lossOnLeaving(null, at)).toBeNull()
    const saved = registerUnsaved({})
    expect(lossOnLeaving(null, at)).toBe('input')
    expect(lossOnLeaving(url('/calendar'), at)).toBe('input')
    saved()
    expect(lossOnLeaving(url('/calendar'), at)).toBeNull()
  })

  it('knows where a form stays on the page', () => {
    clean = [registerUnsaved({ keptOn: '/settings' })]
    expect(lossOnLeaving(url('/settings?tab=security'), at)).toBeNull()
    expect(lossOnLeaving(url('/team?tab=profile'), at)).toBe('input')
    // Another post opens under the same path.
    clean.push(registerUnsaved({}))
    expect(lossOnLeaving(url('/settings?tab=security'), at)).toBe('input')
    expect(lossOnLeaving(url('/settings?tab=profile#main-content'), at)).toBeNull()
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
    expect(lossOnLeaving(null, at)).toBeNull()
    // The page stayed: what is typed there is asked about again.
    vi.advanceTimersByTime(5_000)
    expect(lossOnLeaving(null, at)).toBe('input')
    // The next page has forms of its own.
    leave(go)
    clean.pop()?.()
    clean.push(registerUnsaved({}))
    expect(lossOnLeaving(null, at)).toBe('input')
    vi.useRealTimers()
  })

  it('is asked about again when the page of an ended session stays after all', () => {
    vi.useFakeTimers()
    clean = [registerUnsaved({})]
    releaseUnsaved()
    vi.advanceTimersByTime(9_000)
    expect(lossOnLeaving(null, at)).toBeNull()
    vi.advanceTimersByTime(1_000)
    expect(lossOnLeaving(null, at)).toBe('input')
    vi.useRealTimers()
  })

  it('is not asked about twice, but what came after the answer is', () => {
    const ask = vi.fn()
    const go = vi.fn()
    clean = [setAsker(ask), registerUnsaved({}), registerUnsaved({ ofUser: true })]
    const agreed = typedInWorkspace()
    expect(beforeLeaving(go, { inPlace: true, keepsUser: true, agreed })).toBe(false)
    expect(go).toHaveBeenCalledOnce()
    // A step that takes the forms of the person too was not agreed to.
    expect(beforeLeaving(go, { inPlace: true, agreed })).toBe(true)
    clean.push(registerUnsaved({}))
    expect(beforeLeaving(go, { inPlace: true, keepsUser: true, agreed })).toBe(true)
    expect(ask).toHaveBeenCalledTimes(2)
    expect(go).toHaveBeenCalledOnce()
  })

  it('keeps asking after a step that leaves the page where it is', () => {
    let step = () => {}
    clean = [setAsker((go) => (step = go)), registerUnsaved({})]
    const other = vi.fn()
    beforeLeaving(other, { inPlace: true })
    step()
    expect(other).toHaveBeenCalledOnce()
    expect(lossOnLeaving(url('/dashboard'), at)).toBe('input')
    beforeLeaving(other)
    step()
    expect(lossOnLeaving(url('/dashboard'), at)).toBeNull()
    leave(() => {})
    clean.pop()?.()
  })

  it('keeps the forms of the person when the other workspace is there already', () => {
    const ask = vi.fn()
    const go = vi.fn()
    clean = [setAsker(ask), registerUnsaved({ keptOn: '/settings', ofUser: true })]
    beforeLeaving(go, { inPlace: true, keepsUser: true })
    expect([go.mock.calls.length, ask.mock.calls.length]).toEqual([1, 0])
    beforeLeaving(go, { inPlace: true, keepsUser: false })
    expect(ask).toHaveBeenLastCalledWith(go, 'input', false)
    clean.push(registerUnsaved({ ofUser: true, codes: true }))
    beforeLeaving(go, { inPlace: true })
    expect(ask).toHaveBeenLastCalledWith(go, 'codes', false)
    clean.push(registerUnsaved({}))
    beforeLeaving(go, { inPlace: true, keepsUser: true })
    expect(ask).toHaveBeenLastCalledWith(go, 'input', false)
    expect(go).toHaveBeenCalledOnce()
  })
})
