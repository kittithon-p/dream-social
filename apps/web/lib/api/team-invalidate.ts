import type { QueryClient } from '@tanstack/react-query'

import { queryKeys } from './query-keys'

/** Invalidates what a change to a member touches: removing or suspending one also cancels the invitations they sent. */
export async function invalidateTeam(queryClient: QueryClient, workspaceId: string) {
  await Promise.all([queryKeys.members(workspaceId), queryKeys.invitations(workspaceId)].map((queryKey) => queryClient.invalidateQueries({ queryKey })))
}
