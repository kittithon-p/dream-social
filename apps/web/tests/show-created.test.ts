// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { showCreatedPost } from '@/lib/pages/show-created'
import { beforeLeaving, registerUnsaved, setAsker } from '@/lib/unsaved'

describe('a new post that got its id', () => {
  const adopt = vi.fn()
  const at = () => window.location.pathname + window.location.search

  beforeEach(() => {
    window.history.replaceState(null, '', '/posts/new')
    adopt.mockClear()
  })

  it('is taken over and named in the address, without asking for the page', () => {
    const replaced = vi.spyOn(window.history, 'replaceState')
    showCreatedPost('p1', { adopt, gone: false })
    expect(adopt).toHaveBeenCalledWith('p1')
    expect(at()).toBe('/posts/new?post=p1')
    expect(replaced).toHaveBeenCalledOnce()
    replaced.mockRestore()
  })

  it('changes no address for a composer that is gone', () => {
    showCreatedPost('p1', { adopt, gone: true })
    expect(at()).toBe('/posts/new')
  })

  it('leaves address and form alone once the person has agreed to leave, so that their link is not lost', () => {
    const forget = registerUnsaved({})
    const stop = setAsker((go) => go())
    beforeLeaving(() => undefined)
    showCreatedPost('p1', { adopt, gone: false })
    expect(adopt).not.toHaveBeenCalled()
    expect(at()).toBe('/posts/new')
    stop()
    forget()
    showCreatedPost('p2', { adopt, gone: false })
    expect(at()).toBe('/posts/new?post=p2')
  })
})
