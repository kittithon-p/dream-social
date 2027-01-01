// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, type ComponentProps } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { UnsavedGuard } from '@/components/app/unsaved-guard'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { useLeft } from '@/lib/hooks/use-left'
import { beforeLeaving, registerUnsaved, releaseUnsaved } from '@/lib/unsaved'

import { enDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ replace: () => undefined, push: () => undefined }) }))

let root: Root
/** The browser's Navigation API, as far as the guard listens to it. */
let navigation: EventTarget
const client = new QueryClient()
/** What the component of the present page would ask before it navigates on a late answer. */
let page: { readonly current: boolean }
let next: { readonly current: boolean }

function Page({ seen }: { seen: (left: { readonly current: boolean }) => void }) {
  seen(useLeft())
  return null
}

function render(nextPage = false) {
  const guard = createElement(UnsavedGuard, { key: 'guard' })
  const children = [guard, createElement(Page, { key: 'page', seen: (left) => (page = left) })]
  if (nextPage) children.push(createElement(Page, { key: 'next', seen: (left) => (next = left) }))
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, ...children)
  return act(async () => root.render(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, i18n)))
}

/** As a link of the app does: the guard sees the click first, and the link itself takes it over. */
async function follow(href: string, attributes: Record<string, string> = {}, click: MouseEventInit = {}) {
  const link = document.body.appendChild(document.createElement('a'))
  link.href = href
  for (const [name, value] of Object.entries(attributes)) link.setAttribute(name, value)
  link.addEventListener('click', (event) => event.preventDefault())
  await act(async () => link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, ...click })))
  link.remove()
}

beforeEach(async () => {
  vi.useFakeTimers()
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  window.history.replaceState(null, '', '/brands/new?tab=a')
  navigation = new EventTarget()
  vi.stubGlobal('navigation', navigation)
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await render()
})

afterEach(async () => {
  // A departure of one test does not reach the next.
  vi.runOnlyPendingTimers()
  await act(async () => root.unmount())
  document.body.innerHTML = ''
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('what a late answer may still do once a link was followed', () => {
  it('no longer navigates, before the next page stands', async () => {
    expect(page.current).toBe(false)
    await follow('/calendar')
    expect(page.current).toBe(true)
  })

  it('no longer navigates after a link to another site', async () => {
    await follow('https://example.com/help')
    expect(page.current).toBe(true)
  })

  it('still navigates after a link that leaves the page where it is', async () => {
    await follow('/calendar', { target: '_blank' })
    await follow('/calendar', {}, { metaKey: true })
    await follow('/calendar', {}, { ctrlKey: true })
    await follow('/export.csv', { download: '' })
    await follow('/brands/new?tab=a#main-content')
    await follow('/brands/new?tab=b')
    await follow('mailto:help@example.com')
    expect(page.current).toBe(false)
  })

  it('navigates again when the page stays after all', async () => {
    await follow('/calendar')
    await act(async () => vi.advanceTimersByTime(10_000))
    expect(page.current).toBe(false)
  })

  it('leaves the components of the next page alone', async () => {
    await follow('/calendar')
    await render(true)
    expect(next.current).toBe(false)
    expect(page.current).toBe(true)
  })

  it('waits for the answer to the question about typed text', async () => {
    const typed = registerUnsaved({})
    await follow('/calendar')
    expect(page.current).toBe(false)
    const leave = [...document.querySelectorAll('button')].find((button) => button.textContent === enDict.unsaved.leave)
    await act(async () => leave?.click())
    expect(page.current).toBe(true)
    await act(async () => typed())
  })

  it('no longer navigates once the back button was pressed', async () => {
    const back = (path: string) =>
      act(async () => navigation.dispatchEvent(Object.assign(new Event('navigate', { cancelable: true }), { navigationType: 'traverse', destination: { url: new URL(path, window.location.href).href, key: 'k' } })))
    await back('/brands/new?tab=b')
    expect(page.current).toBe(false)
    await back('/brands')
    expect(page.current).toBe(true)
  })

  it('no longer navigates after a button that opens another page', async () => {
    await act(async () => beforeLeaving(() => undefined, { inPlace: true }))
    expect(page.current).toBe(false)
    await act(async () => beforeLeaving(() => undefined))
    expect(page.current).toBe(true)
  })

  it('no longer navigates once the session has ended', () => {
    releaseUnsaved()
    expect(page.current).toBe(true)
  })

  it('no longer navigates once the component is gone', async () => {
    const left = page
    await act(async () => root.render(null))
    expect(left.current).toBe(true)
  })
})
