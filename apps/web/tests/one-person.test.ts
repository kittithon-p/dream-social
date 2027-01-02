// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, type ComponentProps, type ComponentType } from 'react'
import { createRoot } from 'react-dom/client'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type * as Redirect from '@/lib/auth-redirect'
import { LoginForm } from '@/components/auth/login-form'
import { MfaForm } from '@/components/auth/mfa-form'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { api } from '@/lib/api/endpoints'
import { fetchMe } from '@/lib/api/hooks'
import { queryKeys } from '@/lib/api/query-keys'
import { enterSignedIn, newDocument } from '@/lib/auth-redirect'
import { readPrefill, storePrefill } from '@/lib/pages/prefill'

import { enDict } from './dicts'

const router = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn(), refresh: vi.fn() }))
vi.mock('next/navigation', () => ({ useRouter: () => router, useSearchParams: () => new URLSearchParams('next=/drafts') }))
// The browser's own loading of a document cannot be watched here, so what asks for one is.
vi.mock('@/lib/auth-redirect', async (original) => ({
  ...(await original<typeof Redirect>()),
  newDocument: vi.fn(),
  enterSignedIn: vi.fn(() => new Promise<void>(() => {})),
}))

const person = (id: string) => ({ user: { id, locale: 'en', timezone: 'UTC' }, workspaces: [] }) as never

/** A form of the sign-in pages in the page, with what a person does there. */
async function shown(form: ComponentType) {
  const host = document.body.appendChild(document.createElement('div'))
  const root = createRoot(host)
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(form))
  await act(async () => root.render(createElement(QueryClientProvider, { client: new QueryClient() } as ComponentProps<typeof QueryClientProvider>, i18n)))
  const type = (name: string, value: string) =>
    act(async () => {
      const input = host.querySelector<HTMLInputElement>(`input[name="${name}"]`)!
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
  const send = () => act(async () => host.querySelector('form')!.requestSubmit())
  return { type, send, remove: () => act(() => root.unmount()) }
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.mocked(newDocument).mockClear()
})

describe('a change of the person in a tab', () => {
  it('is a new document when an answer names somebody else, and what was read for the first one goes', async () => {
    const client = new QueryClient()
    client.setQueryData(queryKeys.me, person('ann'))
    client.setQueryData(['workspaces', 'w-ann', 'posts'], ['draft of ann'])
    const me = vi.spyOn(api.me, 'get').mockResolvedValue(person('ann'))
    await fetchMe({ client })
    expect(newDocument).not.toHaveBeenCalled()
    me.mockResolvedValue(person('bob'))
    await fetchMe({ client })
    expect(newDocument).toHaveBeenCalled()
    expect(client.getQueryData(['workspaces', 'w-ann', 'posts'])).toBeUndefined()
  })

  it('is a new document at a sign-in, and nothing waiting for the composer goes with it', async () => {
    const real = await vi.importActual<typeof Redirect>('@/lib/auth-redirect')
    storePrefill({ caption: 'of the one before', linkUrl: '', brandId: 'b1' })
    // jsdom does not load documents, and says so in the output.
    void real.enterSignedIn('/drafts')
    expect(readPrefill()).toBeNull()
  })

  it('gives the button back when the loading was stopped', async () => {
    vi.useFakeTimers()
    const real = await vi.importActual<typeof Redirect>('@/lib/auth-redirect')
    const done = vi.fn()
    void real.enterSignedIn('/drafts').then(done)
    await vi.advanceTimersByTimeAsync(9_000)
    expect(done).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1_000)
    expect(done).toHaveBeenCalled()
    vi.useRealTimers()
  })

  it('signs in with a new document, not with a move inside the one that is there', async () => {
    vi.spyOn(api.auth, 'config').mockResolvedValue({ google_enabled: false } as never)
    vi.spyOn(api.auth, 'login').mockResolvedValue({ mfa_required: false } as never)
    const page = await shown(LoginForm)
    await page.type('email', 'manager@example.com')
    await page.type('password', 'a long enough password')
    await page.send()
    await vi.waitFor(() => expect(enterSignedIn).toHaveBeenCalledWith('/drafts'))
    expect(router.replace).not.toHaveBeenCalled()
    expect(router.push).not.toHaveBeenCalled()
    page.remove()
  })

  it('opens the page again when its loading was stopped, without sending a code that is used up', async () => {
    const verify = vi.spyOn(api.auth, 'verifyMfa').mockRejectedValueOnce(new Error('no network')).mockResolvedValue(undefined as never)
    vi.mocked(enterSignedIn).mockClear()
    vi.mocked(enterSignedIn).mockResolvedValueOnce(undefined)
    const page = await shown(MfaForm)
    await page.type('code', '123456')
    await page.send()
    await vi.waitFor(() => expect(verify).toHaveBeenCalledTimes(1))
    expect(enterSignedIn).not.toHaveBeenCalled()
    await page.type('code', '234567')
    await page.send()
    await vi.waitFor(() => expect(enterSignedIn).toHaveBeenCalledTimes(1))
    await page.send()
    await vi.waitFor(() => expect(enterSignedIn).toHaveBeenCalledTimes(2))
    expect(verify).toHaveBeenCalledTimes(2)
    page.remove()
  })
})
