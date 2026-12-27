import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createElement, type ComponentProps } from 'react'
import { renderToString } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'

import { NoWorkspace } from '@/components/app/no-workspace'
import { I18nProvider } from '@/components/providers/i18n-provider'
import type { Me } from '@/lib/api/schemas'

import { thDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ refresh: () => undefined }) }))

describe('page of a user without a workspace', () => {
  it('renders the create form and sign out outside any dialog', () => {
    const me = { user: { email: 'someone@example.com' }, workspaces: [] } as unknown as Me
    const page = createElement(NoWorkspace, { me })
    const i18n = createElement(I18nProvider, { initialLocale: 'th', initialDict: thDict } as ComponentProps<typeof I18nProvider>, page)
    const html = renderToString(createElement(QueryClientProvider, { client: new QueryClient() } as ComponentProps<typeof QueryClientProvider>, i18n))
    expect(html).toContain(thDict.workspaceForm.title)
    expect(html).toContain(thDict.shell.signOut)
    expect(html).toContain('type="submit"')
  })
})
