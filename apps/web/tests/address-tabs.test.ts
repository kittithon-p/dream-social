// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, type ComponentProps } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { I18nProvider } from '@/components/providers/i18n-provider'
import { TeamView } from '@/components/team/team-view'
import { queryKeys } from '@/lib/api/query-keys'

import { enDict } from './dicts'

const asked = vi.hoisted(() => vi.fn())
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace: asked, push: asked }),
  useSearchParams: () => new URLSearchParams(window.location.search),
}))
vi.mock('@/components/app/app-context', () => ({ useApp: () => ({ can: () => true, workspaceId: 'w' }) }))
vi.mock('@/components/team/members-panel', () => ({ MembersPanel: () => null }))
vi.mock('@/components/team/invitations-panel', () => ({ InvitationsPanel: () => null }))
vi.mock('@/components/team/roles-panel', () => ({ RolesPanel: () => null }))

describe('tabs that follow the address', () => {
  let root: Root
  const client = new QueryClient()
  client.setQueryData(queryKeys.me, null)
  const draw = () => {
    const page = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(TeamView))
    act(() => root.render(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, page)))
  }
  const tab = (name: string) => [...document.querySelectorAll<HTMLElement>('[role="tab"]')].find((item) => item.textContent === name)!

  beforeEach(() => {
    vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
    window.history.replaceState(null, '', '/team')
    root = createRoot(document.body.appendChild(document.createElement('div')))
    asked.mockClear()
  })
  afterEach(() => {
    act(() => root.unmount())
    document.body.replaceChildren()
    vi.unstubAllGlobals()
  })

  it('change at once, without asking the web server for the page', () => {
    draw()
    act(() => void tab(enDict.team.tabs.roles).dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 })))
    expect(window.location.search).toBe('?tab=roles')
    draw()
    expect(tab(enDict.team.tabs.roles).getAttribute('aria-selected')).toBe('true')
    // The focus comes back after a dialog: nothing may be asked that could take the place of a link clicked in between.
    act(() => tab(enDict.team.tabs.roles).blur())
    act(() => tab(enDict.team.tabs.roles).focus())
    expect(asked).not.toHaveBeenCalled()
  })
})
