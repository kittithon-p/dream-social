import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'

import { keepInWorkspace } from '@/lib/api/content-hooks'

/** What a list shows right after it is asked something else, while that answer is still on its way. */
function askedAfter(first: [string, string], then: [string, string]) {
  const client = new QueryClient()
  const options = ([workspaceId, brand]: [string, string]) => ({
    queryKey: ['workspaces', workspaceId, 'posts', brand],
    queryFn: () => new Promise<string>(() => undefined),
    placeholderData: keepInWorkspace(workspaceId),
    staleTime: Infinity,
  })
  client.setQueryData(options(first).queryKey, `rows of ${first.join(' ')}`)
  const observer = new QueryObserver<string>(client, options(first))
  const stop = observer.subscribe(() => undefined)
  observer.setOptions(options(then))
  const result = observer.getCurrentResult()
  stop()
  client.clear()
  return { data: result.data, stale: result.isPlaceholderData }
}

describe('keepInWorkspace', () => {
  it('keeps the rows of another filter of the same workspace until the answer is there', () => {
    expect(askedAfter(['one', 'brand-a'], ['one', 'brand-b'])).toEqual({ data: 'rows of one brand-a', stale: true })
  })

  it('never gives the rows of another workspace', () => {
    expect(askedAfter(['one', 'brand-a'], ['two', 'brand-a'])).toEqual({ data: undefined, stale: false })
  })
})
