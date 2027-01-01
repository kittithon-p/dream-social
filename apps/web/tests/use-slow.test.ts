// @vitest-environment jsdom
import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { useSlow } from '@/lib/hooks/use-slow'

let slow = false
const note = (value: boolean) => {
  slow = value
}

function Probe({ pending, after }: { pending: boolean; after?: number }) {
  note(useSlow(pending, after))
  return null
}

describe('useSlow', () => {
  let root: ReturnType<typeof createRoot>
  const render = (pending: boolean, after?: number) => act(() => root.render(createElement(Probe, { pending, after })))
  const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms))

  beforeEach(() => {
    ;(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true
    vi.useFakeTimers()
    slow = false
    root = createRoot(document.createElement('div'))
  })
  afterEach(() => {
    act(() => root.unmount())
    vi.useRealTimers()
  })

  it('says nothing about a wait that ends sooner than 400ms', () => {
    render(true)
    wait(399)
    expect(slow).toBe(false)
    render(false)
    wait(2000)
    expect(slow).toBe(false)
  })

  it('announces a wait that lasts and keeps the announcement for at least 300ms', () => {
    render(true)
    wait(400)
    expect(slow).toBe(true)
    wait(100)
    render(false)
    expect(slow).toBe(true)
    wait(199)
    expect(slow).toBe(true)
    wait(1)
    expect(slow).toBe(false)
  })

  it('ends at once when the announcement has already been read long enough', () => {
    render(true)
    wait(2000)
    render(false)
    wait(0)
    expect(slow).toBe(false)
  })

  it('counts two short waits apart, not together', () => {
    render(true)
    wait(300)
    render(false)
    render(true)
    wait(300)
    expect(slow).toBe(false)
  })

  it('takes another limit', () => {
    render(true, 1300)
    wait(1299)
    expect(slow).toBe(false)
    wait(1)
    expect(slow).toBe(true)
  })
})
