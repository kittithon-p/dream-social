import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'

import { invalidateContent } from '@/lib/api/content-invalidate'

describe('what a change to a post refreshes', () => {
  it('includes the repeat series of the post, so the button of a new series appears', async () => {
    const client = new QueryClient()
    // The keys of usePostSeries and useSeries (lib/api/series.ts).
    const keys = [['workspaces', 'w', 'series', 'post', 'p'], ['workspaces', 'w', 'series', 's']]
    keys.forEach((key) => client.setQueryData(key, []))
    await invalidateContent(client, 'w')
    for (const key of keys) expect(client.getQueryState(key)?.isInvalidated, key.join('/')).toBe(true)
  })
})
