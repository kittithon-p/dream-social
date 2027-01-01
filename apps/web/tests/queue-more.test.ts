import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createElement, type ComponentProps, type FunctionComponent } from 'react'
import { renderToString } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'

import { PublishingWidgets } from '@/components/dashboard/publishing-widgets'
import { I18nProvider } from '@/components/providers/i18n-provider'
import { QueueView } from '@/components/queue/queue-view'
import { contentKeys } from '@/lib/api/content-keys'
import { queueResponseSchema } from '@/lib/api/content-schemas'

import { enDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ replace: () => undefined, push: () => undefined }), usePathname: () => '/', useSearchParams: () => new URLSearchParams() }))
vi.mock('@/components/app/app-context', () => ({
  useApp: () => ({ workspaceId: 'w', selectedBrand: null, access: { all_brands: true }, can: () => true }),
  useViewerTimeZone: () => 'UTC',
}))

const item = { target_id: 't', post_id: 'p', brand_id: 'b', social_account_id: 'a', provider: 'mock', status: 'SCHEDULED', scheduled_at: '2030-01-01T00:00:00Z' }

/** The page with the answer of the server to the queue; `has_more` says that the list was cut. */
function render(page: FunctionComponent, hasMore: boolean | undefined) {
  const client = new QueryClient()
  client.setQueryData(contentKeys.queue('w', 'all'), queueResponseSchema.parse({ items: [item], pauses: [], has_more: hasMore }))
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(page))
  return renderToString(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, i18n))
}

describe('a queue longer than one answer', () => {
  it('is counted as "or more" on the dashboard and on the queue page', () => {
    expect(render(PublishingWidgets, true)).toContain('1+ destinations queued')
    expect(render(QueueView, true)).toContain('1+ posts waiting')
  })

  it('is counted exactly when the server has no more, or does not say', () => {
    for (const hasMore of [false, undefined]) {
      expect(render(PublishingWidgets, hasMore)).toContain('1 destination queued')
      expect(render(QueueView, hasMore)).toContain('1 post waiting')
    }
  })
})
