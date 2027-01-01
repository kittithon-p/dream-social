import type { QueryClient } from '@tanstack/react-query'

import { queryKeys } from './query-keys'

/** Invalidates what a change to a role touches: it may cancel open invitations. */
export async function invalidateRoles(queryClient: QueryClient, workspaceId: string) {
  await Promise.all([queryKeys.roles(workspaceId), queryKeys.invitations(workspaceId)].map((queryKey) => queryClient.invalidateQueries({ queryKey })))
}

/** Invalidates what a change to a member touches: removing, suspending or lowering one also cancels invitations they sent. */
export async function invalidateTeam(queryClient: QueryClient, workspaceId: string) {
  await Promise.all([queryKeys.members(workspaceId), queryKeys.invitations(workspaceId)].map((queryKey) => queryClient.invalidateQueries({ queryKey })))
}
