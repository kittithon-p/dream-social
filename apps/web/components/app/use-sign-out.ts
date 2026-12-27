'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

import { useI18n } from '@/components/providers/i18n-provider'
import { api } from '@/lib/api/endpoints'
import { hardNavigate } from '@/lib/auth-redirect'
import { errorMessage } from '@/lib/errors'
import { announceSession } from '@/lib/session-signal'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'

/** Signs out, clears every cached query and hard-navigates (to /login by default) so no stale data survives. */
export function useSignOut(to = '/login?reason=signed_out') {
  const { dict } = useI18n()
  const queryClient = useQueryClient()
  const resetWorkspace = useWorkspaceStore((state) => state.reset)
  return useMutation({
    mutationFn: api.auth.logout,
    meta: { skipAuthRedirect: true },
    onSuccess: () => {
      announceSession(null)
      queryClient.clear()
      resetWorkspace()
      hardNavigate(to)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
}