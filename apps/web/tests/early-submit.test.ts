// @vitest-environment jsdom
import { readdirSync, readFileSync } from 'node:fs'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, type ComponentProps } from 'react'
import { NextRequest } from 'next/server'
import { hydrateRoot, type Root } from 'react-dom/client'
import { renderToString } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { LoginForm } from '@/components/auth/login-form'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { api } from '@/lib/api/endpoints'
import { proxy } from '@/proxy'

import { enDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: () => undefined }), useSearchParams: () => new URLSearchParams() }))

/** Every form in the source, with the file it stands in. */
const forms = () => {
  const dir = `${import.meta.dirname}/../components`
  const files = readdirSync(dir, { recursive: true, encoding: 'utf8' }).filter((file) => file.endsWith('.tsx'))
  return files.flatMap((file) => [...readFileSync(`${dir}/${file}`, 'utf8').matchAll(/<form\b[\s\S]*?<\/form>/g)].map(([text]) => ({ file, text })))
}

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

  it('has the same button in every form of these pages', () => {
    const auth = forms().filter(({ file }) => file.startsWith('auth/'))
    expect(auth.length).toBeGreaterThan(8)
    for (const { file, text } of auth) expect(text, file).toContain('<SubmitButton')
  })
})

describe('a form sent by something else than the page', () => {
  // Some password managers send a form without asking the page; what was typed then belongs into the body.
  it('never puts what was typed into the address', () => {
    expect(forms().length).toBeGreaterThan(40)
    expect(forms().filter(({ text }) => !/^<form\s+method="post"/.test(text)).map(({ file }) => file)).toEqual([])
  })

  it('leaves nothing secret in an address that an older version made', () => {
    const where = (path: string) => proxy(new NextRequest(`https://social.example${path}`)).headers.get('location')
    expect(where('/login?email=ann%40example.com&password=secret&next=%2Fqueue')).toBe('https://social.example/login?email=ann%40example.com&next=%2Fqueue')
    expect(where('/reset-password?token=t1&password=secret&confirm=secret')).toBe('https://social.example/reset-password?token=t1')
    expect(where('/login/mfa?code=123456')).toBe('https://social.example/login/mfa')
    expect(where('/login/mfa?recovery_code=abcd-efgh')).toBe('https://social.example/login/mfa')
    for (const path of ['/login?next=%2Fqueue', '/reset-password?token=t1', '/login/mfa']) expect(where(path)).toBeNull()
  })
})
