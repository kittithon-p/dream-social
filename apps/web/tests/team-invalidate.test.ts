import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'

import { queryKeys } from '@/lib/api/query-keys'
import { invalidateTeam } from '@/lib/api/team-invalidate'

describe('what removing or suspending a member refreshes', () => {
  it('includes the open invitations, which the server cancels with it', async () => {
    const client = new QueryClient()
    const keys = [queryKeys.members('w'), queryKeys.invitations('w')]
    keys.forEach((key) => client.setQueryData(key, []))
    await invalidateTeam(client, 'w')
    for (const key of keys) expect(client.getQueryState(key)?.isInvalidated, key.join('/')).toBe(true)
  })
})
