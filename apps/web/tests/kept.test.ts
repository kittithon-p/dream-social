// @vitest-environment jsdom
import { QueryClient, QueryClientProvider, type QueryKey } from '@tanstack/react-query'
import { act, createElement, type ComponentProps, type ComponentType } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ActivityView } from '@/components/activity/activity-view'
import { Kept } from '@/components/common/waiting'
import { ArticlesPanel } from '@/components/integrations/articles-panel'
import { NoticesView } from '@/components/notifications/notices-view'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { SocialAccountsView } from '@/components/social/social-accounts-view'
import { TemplatesPanel } from '@/components/templates/templates-panel'
import { setTransport } from '@/lib/api/client'
import { articlesQuery, auditQuery, capabilitiesQuery, noticesPageQuery, socialAccountsQuery, templatesQuery } from '@/lib/api/queries'
import { queryKeys } from '@/lib/api/query-keys'

import { enDict } from './dicts'

const app = vi.hoisted(() => ({ brand: undefined as undefined | { id: string; name: string }, search: '' }))
vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace: vi.fn(), push: vi.fn(), refresh: vi.fn() }),
  usePathname: () => '/',
  useSearchParams: () => new URLSearchParams(app.search),
}))
vi.mock('@/components/app/app-context', () => ({
  useApp: () => ({ can: () => true, workspaceId: 'w', brands: [], selectedBrand: app.brand, brandsQuery: { isPending: false, isSuccess: true }, access: { all_brands: true }, user: { id: 'u' } }),
}))
vi.mock('@/components/onboarding/getting-started', () => ({ GettingStarted: () => null }))

let root: Root
const mount = (client: QueryClient, child: () => React.ReactNode) => {
  const draw = () => {
    const page = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, child())
    act(() => root.render(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, page)))
  }
  draw()
  return draw
}
const newClient = () => {
  const client = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity, retry: false } } })
  client.setQueryData(queryKeys.me, null)
  return client
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  // No further answer ever comes: what is seen is what stands while the server is asked.
  setTransport(() => new Promise<Response>(() => {}))
  app.brand = undefined
  app.search = ''
  root = createRoot(document.body.appendChild(document.createElement('div')))
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
  setTransport((url, init) => fetch(url, init))
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('Kept', () => {
  it('says that it is loading only when the wait lasts, in a status that is always there', () => {
    vi.useFakeTimers()
    let busy = false
    const draw = mount(newClient(), () => createElement(Kept, { busy } as ComponentProps<typeof Kept>, 'what was there'))
    const status = document.querySelector('[role="status"]')!
    expect(status.textContent).toBe('')
    busy = true
    draw()
    act(() => vi.advanceTimersByTime(399))
    expect(status.textContent).toBe('')
    act(() => vi.advanceTimersByTime(1))
    expect(document.querySelector('[role="status"]')).toBe(status)
    expect(status.textContent).toBe(enDict.common.loading)
    // A screen reader may hold back what changes inside a busy element.
    expect(status.closest('[aria-busy]')).toBeNull()
    busy = false
    draw()
    act(() => vi.advanceTimersByTime(300))
    expect(status.textContent).toBe('')
  })
})

const emptyPage = (extra: object) => ({ pages: [{ data: [], ...extra }], pageParams: [null] })
const brand = { id: 'b', name: 'Brand' }
const lists: [string, ComponentType, QueryKey, unknown, string, () => void][] = [
  ['accounts', SocialAccountsView, socialAccountsQuery('w', undefined).queryKey, [], enDict.socialAccounts.emptyTitle, () => (app.brand = brand)],
  ['templates', TemplatesPanel, templatesQuery('w', undefined).queryKey, [], enDict.templates.emptyTitle, () => (app.brand = brand)],
  ['articles', ArticlesPanel, articlesQuery('w', { brand_id: undefined, status: '' }).queryKey, emptyPage({ nextCursor: null }), enDict.integrationsPage.noArticlesTitle, () => (app.brand = brand)],
  ['notices', NoticesView, noticesPageQuery('w', { unread: false, kind: '', brand_id: undefined }).queryKey, emptyPage({ next_cursor: null, unread_count: 0 }), enDict.notifications.empty, () => (app.brand = brand)],
  ['activity', ActivityView, auditQuery('w', '', 50).queryKey, emptyPage({ nextCursor: null }), enDict.activity.emptyTitle, () => (app.search = 'action=post.')],
]

describe('an empty list while another filter of it is asked', () => {
  it.each(lists)('%s: says nothing is there only as a busy answer', (_name, View, key, data, title, choose) => {
    const client = newClient()
    client.setQueryData(key, data)
    // The accounts page is drawn only once it also knows what each account can do.
    client.setQueryData(capabilitiesQuery('w').queryKey, { registered_providers: [], matrix: { capability_keys: [], platforms: {} } } as never)
    const draw = mount(client, () => createElement(View))
    const said = () => [...document.querySelectorAll('[aria-busy]')].filter((element) => element.textContent?.includes(title)).map((element) => element.getAttribute('aria-busy'))
    expect(said()).toEqual(['false'])
    choose()
    draw()
    expect(said()).toEqual(['true'])
  })
})
