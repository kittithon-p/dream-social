import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'

import { queryKeys } from '@/lib/api/query-keys'
import { invalidateRoles, invalidateTeam } from '@/lib/api/team-invalidate'
import { invitationNote } from '@/lib/pages/team'

describe('what removing or suspending a member refreshes', () => {
  it('includes the open invitations, which the server cancels with it', async () => {
    const client = new QueryClient()
    const keys = [queryKeys.members('w'), queryKeys.invitations('w')]
    keys.forEach((key) => client.setQueryData(key, []))
    await invalidateTeam(client, 'w')
    for (const key of keys) expect(client.getQueryState(key)?.isInvalidated, key.join('/')).toBe(true)
  })
})

describe('what saving a role refreshes', () => {
  it('includes the open invitations, which the server may cancel with it', async () => {
    const client = new QueryClient()
    const keys = [queryKeys.roles('w'), queryKeys.invitations('w')]
    keys.forEach((key) => client.setQueryData(key, []))
    await invalidateRoles(client, 'w')
    for (const key of keys) expect(client.getQueryState(key)?.isInvalidated, key.join('/')).toBe(true)
  })
})

describe('what the message after a change says about invitations', () => {
  it('says it only when some were cancelled', () => {
    expect(invitationNote(2, 'cancelled')).toEqual({ description: 'cancelled' })
    expect(invitationNote(0, 'cancelled')).toBeUndefined()
    expect(invitationNote(undefined, 'cancelled')).toBeUndefined()
  })
})
