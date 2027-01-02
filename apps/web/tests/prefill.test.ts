// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, Profiler, type ComponentProps } from 'react'
import { createRoot, hydrateRoot, type Root } from 'react-dom/client'
import { renderToString } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ComposerPage } from '@/components/composer/composer-form'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { setTransport } from '@/lib/api/client'
import { clearPrefill, readPrefill, storePrefill } from '@/lib/pages/prefill'

import { enDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ replace: () => undefined, push: () => undefined }), usePathname: () => '/posts/new', useSearchParams: () => new URLSearchParams() }))
vi.mock('@/components/app/app-context', () => {
  const brands = [{ id: 'b1', name: 'One', status: 'active' }, { id: 'b2', name: 'Two', status: 'active' }]
  return {
    useApp: () => ({ workspaceId: 'w', brands, brandsQuery: { isSuccess: true, isLoading: false }, selectedBrand: null, access: { all_brands: true }, can: () => true }),
    useViewerTimeZone: () => 'UTC',
  }
})

const page = () => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(ComposerPage))
  return createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, i18n)
}
const caption = (host: Element) => host.querySelector('textarea')!

let root: Root | undefined
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.stubGlobal('ResizeObserver', class {
    observe() {}
    disconnect() {}
  })
  setTransport(() => new Promise(() => undefined))
})
afterEach(() => {
  act(() => root?.unmount())
  document.body.replaceChildren()
  clearPrefill()
})

describe('a text another page hands over to a new post', () => {
  it('comes once React has taken over the page the server drew, and nothing on it is drawn again', async () => {
    const host = document.body.appendChild(document.createElement('div'))
    host.innerHTML = renderToString(page())
    const drawn = caption(host)
    storePrefill({ caption: 'A new article', linkUrl: '', brandId: 'b2' })
    const thrownAway = vi.fn()
    await act(async () => {
      root = hydrateRoot(host, page(), { onRecoverableError: thrownAway })
    })
    expect(thrownAway).not.toHaveBeenCalled()
    expect(caption(host)).toBe(drawn)
    expect(drawn.value).toBe('A new article')
    expect(host.querySelector('select')!.value).toBe('b2')
    expect(readPrefill()).toBeNull()
  })

  it('is there in the first picture of a composer opened by a click, and a later new post starts blank', async () => {
    storePrefill({ caption: 'A new article', linkUrl: '', brandId: 'b2' })
    const host = document.body.appendChild(document.createElement('div'))
    const pictures: string[] = []
    const watched = createElement(Profiler, { id: 'composer', onRender: () => void pictures.push(caption(host).value) }, page())
    await act(async () => {
      root = createRoot(host)
      root.render(watched)
    })
    expect(pictures[0]).toBe('A new article')
    act(() => root!.unmount())
    await act(async () => {
      root = createRoot(host)
      root.render(page())
    })
    expect(caption(host).value).toBe('')
  })
})
