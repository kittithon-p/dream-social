// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, useEffect, type ComponentProps } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ChoicesProvider } from '@/components/app/choices'
import { UnsavedGuard } from '@/components/app/unsaved-guard'
import { useWorkspaceSwitch } from '@/components/app/use-workspace-switch'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { setTransport } from '@/lib/api/client'
import { workspaceQuery } from '@/lib/api/queries'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'
import { beforeLeaving, registerUnsaved, releaseUnsaved, type UnsavedForm } from '@/lib/unsaved'

import { enDict } from './dicts'

const router = vi.hoisted(() => ({ refresh: vi.fn(), push: vi.fn(), replace: vi.fn() }))
vi.mock('next/navigation', () => ({ useRouter: () => router, usePathname: () => '/settings' }))

const cookie = () => decodeURIComponent(/(?:^|; )ds_workspace=([^;]*)/.exec(document.cookie)?.[1] ?? '')
const chosen = () => useWorkspaceStore.getState().workspaceId

let root: Root
let client: QueryClient
let setWorkspace: (id: string) => void
const given = (change: (id: string) => void) => (setWorkspace = change)
let forms: (() => void)[] = []

function Screen() {
  const workspaceId = useWorkspaceStore((state) => state.workspaceId)
  const { setWorkspace: change } = useWorkspaceSwitch(workspaceId!)
  useEffect(() => {
    given(change)
  }, [change])
  return null
}

/** The frame as the server has drawn it for a workspace; the first time this is the page as it opened. */
function drawn(workspaceId: string) {
  const value = { workspaceId, brandId: 'all', sidebarCollapsed: false }
  const inside = [createElement(UnsavedGuard, { key: 'guard' }), createElement(Screen, { key: 'screen' })]
  const choices = createElement(ChoicesProvider, { value } as ComponentProps<typeof ChoicesProvider>, ...inside)
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, choices)
  return act(async () => root.render(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, i18n)))
}

const type = (form: UnsavedForm = {}) => forms.push(registerUnsaved(form))
const choose = (id: string) => act(async () => setWorkspace(id))
const button = (label: string) => [...document.querySelectorAll('button')].find((b) => b.textContent === label)
const asked = () => document.body.textContent!.includes(enDict.unsaved.title)
const leave = () => act(async () => button(enDict.unsaved.leave)!.click())
const stay = () => act(async () => button(enDict.common.cancel)!.click())
const signOut = vi.fn()
const askToSignOut = () => act(async () => void beforeLeaving(signOut, { inPlace: true }))
const follow = async (href: string) => {
  const link = document.body.appendChild(Object.assign(document.createElement('a'), { href }))
  await act(async () => link.click())
  link.remove()
}

beforeEach(async () => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  router.refresh.mockClear()
  router.push.mockClear()
  signOut.mockClear()
  // Workspaces 'b' and 'c' can be read; anything else is refused.
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  for (const id of ['a', 'b', 'c']) client.setQueryData(workspaceQuery(id).queryKey, {} as never)
  setTransport(async () => Response.json({ error: { code: 'forbidden' } }, { status: 403 }))
  useWorkspaceStore.getState().setWorkspace('a')
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await drawn('a')
})

afterEach(async () => {
  // A choice of the present workspace ends whatever is under way.
  releaseUnsaved()
  await act(async () => setWorkspace(chosen()!))
  forms.forEach((remove) => remove())
  forms = []
  act(() => root.unmount())
  document.body.replaceChildren()
})

describe('another workspace chosen while something typed is not saved', () => {
  it('is asked about at the choice; staying asks the server for nothing and changes nothing', async () => {
    type()
    await choose('b')
    expect(asked()).toBe(true)
    expect(router.refresh).not.toHaveBeenCalled()
    expect(cookie()).toBe('a:all')
    await stay()
    expect(router.refresh).not.toHaveBeenCalled()
    expect(cookie()).toBe('a:all')
    expect(chosen()).toBe('a')
  })

  it('keeps the screen after leaving until the other one has come, and changes once', async () => {
    type()
    await choose('b')
    await leave()
    expect(router.refresh).toHaveBeenCalledTimes(1)
    expect(cookie()).toBe('b:all')
    expect(chosen()).toBe('a')
    await drawn('b')
    expect(chosen()).toBe('b')
    expect(asked()).toBe(false)
  })

  it('does not ask about the forms of the person, which stay', async () => {
    type({ ofUser: true })
    await choose('b')
    expect(asked()).toBe(false)
    await drawn('b')
    expect(chosen()).toBe('b')
  })

  it('asks about them before the page goes when the other workspace cannot be read', async () => {
    type({ ofUser: true })
    await choose('gone')
    await drawn('gone')
    expect(asked()).toBe(true)
    expect(chosen()).toBe('a')
    expect(cookie()).toBe('a:all')
    await leave()
    expect(chosen()).toBe('gone')
  })
})

describe('what is typed while the other workspace is on its way', () => {
  it('is asked about before the page changes; staying keeps it, and the next page is drawn for it', async () => {
    await choose('b')
    type()
    expect(asked()).toBe(false)
    await drawn('b')
    expect(asked()).toBe(true)
    expect(chosen()).toBe('a')
    await stay()
    expect(chosen()).toBe('a')
    expect(cookie()).toBe('a:all')
  })

  it('goes when the person agrees, without another look at the server', async () => {
    await choose('b')
    type()
    await drawn('b')
    await leave()
    expect(chosen()).toBe('b')
    expect(cookie()).toBe('b:all')
    expect(router.refresh).toHaveBeenCalledTimes(1)
  })

  it('goes along with the answer to a question that is open already', async () => {
    await choose('b')
    type()
    await follow('/media')
    expect(asked()).toBe(true)
    await drawn('b')
    expect(chosen()).toBe('a')
    await leave()
    expect(router.push).toHaveBeenCalledWith('/media')
    expect(chosen()).toBe('b')
    expect(asked()).toBe(false)
  })

  it('is asked about again after the person stayed for a link, whatever was agreed to before', async () => {
    type()
    await choose('b')
    await leave()
    await follow('/media')
    await stay()
    await drawn('b')
    expect(asked()).toBe(true)
    expect(chosen()).toBe('a')
    await stay()
    expect(chosen()).toBe('a')
    expect(cookie()).toBe('a:all')
  })

  it('is asked about again after the person stayed signed in, whatever was agreed to before', async () => {
    type()
    await choose('b')
    await leave()
    await askToSignOut()
    await stay()
    await drawn('b')
    expect(asked()).toBe(true)
    expect(chosen()).toBe('a')
    await stay()
    expect(chosen()).toBe('a')
    expect(signOut).not.toHaveBeenCalled()
  })

  it('does not change the page under the question of signing out', async () => {
    type()
    await choose('b')
    await leave()
    await askToSignOut()
    await drawn('b')
    expect(asked()).toBe(true)
    expect(chosen()).toBe('a')
    await stay()
    expect(asked()).toBe(false)
    expect(chosen()).toBe('a')
    expect(cookie()).toBe('a:all')
    expect(signOut).not.toHaveBeenCalled()
  })

  it('stays with the page while the question for a link is open, and staying keeps both', async () => {
    type()
    await choose('b')
    await leave()
    await follow('/media')
    await drawn('b')
    expect(chosen()).toBe('a')
    await stay()
    expect(asked()).toBe(false)
    expect(chosen()).toBe('a')
    expect(cookie()).toBe('a:all')
    expect(router.push).not.toHaveBeenCalled()
  })
})

describe('a choice made while an earlier one is on its way', () => {
  it('wins, and the late answer for the earlier one changes nothing', async () => {
    type()
    await choose('b')
    await leave()
    await choose('c')
    expect(asked()).toBe(false)
    expect(cookie()).toBe('c:all')
    await drawn('b')
    expect(chosen()).toBe('a')
    await drawn('c')
    expect(chosen()).toBe('c')
  })

  it('asks about what was typed since the first one, and staying gives up both', async () => {
    await choose('b')
    type()
    await choose('c')
    expect(asked()).toBe(true)
    await drawn('b')
    expect(chosen()).toBe('a')
    await stay()
    expect(asked()).toBe(false)
    expect(cookie()).toBe('a:all')
    await drawn('c')
    expect(chosen()).toBe('a')
  })

  it('goes on after the question when the person agrees', async () => {
    type()
    await choose('b')
    await leave()
    type()
    await choose('c')
    await leave()
    await drawn('c')
    expect(chosen()).toBe('c')
    expect(asked()).toBe(false)
  })

  it('may go back to the present workspace', async () => {
    await choose('b')
    await choose('a')
    expect(cookie()).toBe('a:all')
    await drawn('b')
    expect(chosen()).toBe('a')
  })
})
