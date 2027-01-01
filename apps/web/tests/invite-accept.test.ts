import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createElement, type ComponentProps } from 'react'
import { renderToString } from 'react-dom/server'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { InviteAccept } from '@/components/auth/invite-accept'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { queryKeys } from '@/lib/api/query-keys'
import { formatDateTime } from '@/lib/datetime'

import { enDict, thDict } from './dicts'

vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace: () => undefined, push: () => undefined }),
  useSearchParams: () => new URLSearchParams('token=t'),
}))

afterEach(() => vi.unstubAllEnvs())

describe('invitation page', () => {
  it('shows the expiry in the time zone of the browser to a person who is not signed in', () => {
    vi.stubEnv('TZ', 'America/New_York')
    const expires = '2027-01-08T03:00:00Z'
    const client = new QueryClient()
    client.setQueryData(queryKeys.me, null)
    client.setQueryData(queryKeys.invitationLookup('t'), { email: 'new@example.com', workspace_name: 'W', role_name: 'Editor', expires_at: expires, user_exists: false })
    const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(InviteAccept))
    const html = renderToString(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, i18n))
    expect(html).toContain(formatDateTime(expires, { locale: 'en', timeZone: 'America/New_York' }))
  })

  it('shows a custom role under its own name, also when a system role has the same name', () => {
    const client = new QueryClient()
    client.setQueryData(queryKeys.me, null)
    client.setQueryData(queryKeys.invitationLookup('t'), { email: 'new@example.com', workspace_name: 'W', role_key: 'viewer_custom', role_name: 'Viewer', user_exists: false })
    const i18n = createElement(I18nProvider, { initialLocale: 'th', initialDict: thDict } as ComponentProps<typeof I18nProvider>, createElement(InviteAccept))
    const html = renderToString(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, i18n))
    expect(html).toContain('Viewer')
    expect(html).not.toContain(thDict.roleNames.viewer)
  })
})
