// @vitest-environment jsdom
// @vitest-environment-options {"url": "https://app.test/social-accounts"}
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, type ComponentProps } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { I18nProvider } from '@/components/providers/i18n-provider'
import { useConnectFlow } from '@/components/social/use-connect-flow'
import { depart } from '@/lib/unsaved'

import { enDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ replace: () => undefined, push: () => undefined }) }))
vi.mock('@/components/app/app-context', () => ({ useApp: () => ({ workspaceId: 'w', can: () => false }) }))

let root: Root
let flow: ReturnType<typeof useConnectFlow>
/** Hands the sign-in address to the request that waits for it. */
let answer: () => Promise<void>

function Page({ seen }: { seen: (value: ReturnType<typeof useConnectFlow>) => void }) {
  seen(useConnectFlow({ registered: [], brandId: 'b', accountCounts: new Map() }))
  return null
}

beforeEach(async () => {
  vi.useFakeTimers()
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  // A place on this page stands for the platform: jsdom goes there and nowhere else.
  const address = JSON.stringify({ data: { authorize_url: 'https://app.test/social-accounts#platform' } })
  vi.stubGlobal('fetch', () => new Promise<Response>((resolve) => {
    answer = async () => {
      resolve(new Response(address, { status: 200 }))
      await act(async () => vi.advanceTimersByTimeAsync(100))
    }
  }))
  window.history.replaceState(null, '', '/social-accounts')
  root = createRoot(document.body.appendChild(document.createElement('div')))
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(Page, { seen: (value) => (flow = value) }))
  await act(async () => root.render(createElement(QueryClientProvider, { client: new QueryClient() } as ComponentProps<typeof QueryClientProvider>, i18n)))
})

afterEach(async () => {
  vi.runOnlyPendingTimers()
  await act(async () => root.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

async function connect() {
  await act(async () => {
    flow.start('facebook')
    await vi.advanceTimersByTimeAsync(0)
  })
}

describe('the sign-in address that was asked for', () => {
  it('takes the person to the platform', async () => {
    await connect()
    await answer()
    expect(window.location.hash).toBe('#platform')
  })

  it('does not take along a person who set out to another page meanwhile', async () => {
    await connect()
    depart()
    await answer()
    expect(window.location.hash).toBe('')
  })
})
