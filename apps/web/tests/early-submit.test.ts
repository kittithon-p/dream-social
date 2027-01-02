// @vitest-environment jsdom
import { readdirSync, readFileSync } from 'node:fs'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, type ComponentProps } from 'react'
import { hydrateRoot, type Root } from 'react-dom/client'
import { renderToString } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { LoginForm } from '@/components/auth/login-form'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { api } from '@/lib/api/endpoints'

import { enDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: () => undefined }), useSearchParams: () => new URLSearchParams() }))

const page = () => {
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(LoginForm))
  return createElement(QueryClientProvider, { client: new QueryClient() } as ComponentProps<typeof QueryClientProvider>, i18n)
}

let root: Root | undefined
beforeEach(() => vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true))
afterEach(() => {
  act(() => root?.unmount())
  document.body.replaceChildren()
})

describe('a sign-in page before React has taken it over', () => {
  it('sends nothing, looks as it will look, and keeps what was typed', async () => {
    vi.spyOn(api.auth, 'config').mockReturnValue(new Promise(() => undefined))
    const login = vi.spyOn(api.auth, 'login').mockReturnValue(new Promise(() => undefined))
    const host = document.body.appendChild(document.createElement('div'))
    host.innerHTML = renderToString(page())
    const form = host.querySelector('form')!
    const button = host.querySelector<HTMLButtonElement>('button[type="submit"]')!
    const sent = vi.fn((event: Event) => event.preventDefault())
    form.addEventListener('submit', sent)
    host.querySelector<HTMLInputElement>('input[name="email"]')!.value = 'ann@example.com'
    host.querySelector<HTMLInputElement>('input[name="password"]')!.value = 'secret-of-ann'
    // Enter in a field asks the first submit button of the form; one that is off stops it, like a click on it.
    button.click()
    expect(sent).not.toHaveBeenCalled()
    expect(button.disabled).toBe(true)
    expect(button.className).toContain('disabled:opacity-100')

    await act(async () => {
      root = hydrateRoot(host, page())
    })
    expect(button.disabled).toBe(false)
    expect(button.className).not.toContain('disabled:opacity-100')
    await act(async () => button.click())
    expect(login.mock.calls[0]?.[0]).toEqual({ email: 'ann@example.com', password: 'secret-of-ann' })
  })

  it('has the same button in every form, and no form that would put a secret into the address', () => {
    const dir = `${import.meta.dirname}/../components/auth`
    const forms = readdirSync(dir).flatMap((file) => [...readFileSync(`${dir}/${file}`, 'utf8').matchAll(/<form\b[\s\S]*?<\/form>/g)].map(([text]) => ({ file, text })))
    expect(forms.length).toBeGreaterThan(8)
    for (const { file, text } of forms) {
      expect(text, file).toContain('<SubmitButton')
      if (text.includes('register(')) expect(text, file).toMatch(/^<form\s+method="post"/)
    }
  })
})
