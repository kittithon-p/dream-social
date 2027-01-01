// @vitest-environment jsdom
import { QueryClient, QueryClientProvider, useMutation } from '@tanstack/react-query'
import { act, createElement, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { useKeptStep } from '@/lib/hooks/use-kept-step'

type Answer = { resolve: (version: string) => void; reject: (reason?: string) => void }

/** The composer in small: an autosave that gives a new version, and a step that goes out with the version on the page. */
type Page = { kept: string | null; autosave: () => void; press: (step: string) => void }

let page: Page
let sent: string[]
let answer: Answer

function Composer({ show }: { show: (page: Page) => void }) {
  const [version, setVersion] = useState('v1')
  const [conflict, setConflict] = useState(false)
  const save = useMutation({
    mutationFn: () =>
      new Promise<string>((resolve, reject) => {
        answer = { resolve, reject: (reason = 'lost') => reject(new Error(reason)) }
      }),
    onSuccess: (next) => setVersion(next),
    onError: (error) => setConflict(error.message === 'conflict'),
  })
  const [step, keep] = useKeptStep<string>(save.isPending, conflict, (name) => sent.push(`${name} ${version}`))
  useEffect(() => {
    show({ kept: step, autosave: () => save.mutate(), press: (name) => (save.isPending ? keep(name) : void sent.push(`${name} ${version}`)) })
  })
  return null
}

describe('a step pressed while the page saves itself', () => {
  let root: ReturnType<typeof createRoot>
  const tick = () => act(() => vi.advanceTimersByTimeAsync(10))
  const run = async (action: () => void) => {
    await act(async () => action())
    await tick()
  }

  beforeEach(async () => {
    ;(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true
    vi.useFakeTimers()
    sent = []
    root = createRoot(document.createElement('div'))
    await act(async () => root.render(createElement(QueryClientProvider, { client: new QueryClient() }, createElement(Composer, { show: (next: Page) => (page = next) }))))
    await run(() => page.autosave())
  })
  afterEach(() => {
    act(() => root.unmount())
    vi.useRealTimers()
  })

  it('waits for the answer and is done once, with the version it gave', async () => {
    await run(() => page.press('submit'))
    await run(() => page.press('submit'))
    expect(sent).toEqual([])
    expect(page.kept).toBe('submit')
    await run(() => answer.resolve('v2'))
    expect(sent).toEqual(['submit v2'])
    expect(page.kept).toBeNull()
    await tick()
    expect(sent).toHaveLength(1)
  })

  it('is done as well after a save that failed: it makes its own save then', async () => {
    await run(() => page.press('schedule'))
    await run(() => answer.reject())
    expect(sent).toEqual(['schedule v1'])
  })

  it('is dropped by a version conflict: the person is asked first', async () => {
    await run(() => page.press('publish'))
    await run(() => answer.reject('conflict'))
    expect(sent).toEqual([])
    expect(page.kept).toBeNull()
  })
})
