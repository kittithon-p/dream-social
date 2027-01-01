'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { startTransition, useCallback, useState } from 'react'

import { workspaceQuery } from '@/lib/api/queries'
import { askAsFor, askAsShown, useWorkspaceStore } from '@/lib/stores/workspace-store'
import { beforeLeaving } from '@/lib/unsaved'

import { drawnFor } from './choices'

/** A switch that takes longer than this shows that it is under way. */
const SLOW_SWITCH = 400
/** The workspace asked for last while a switch is under way: an earlier choice that answers late is dropped. */
const wanted = { id: null as string | null }

/**
 * Typed values that the other workspace would take away are asked about at the choice, before anything is asked of the
 * server. The present screen then stays until the server has sent this page as the other workspace shows it, and changes
 * once.
 */
export function useWorkspaceSwitch(workspaceId: string) {
  const queryClient = useQueryClient()
  const router = useRouter()
  const setWorkspaceInStore = useWorkspaceStore((state) => state.setWorkspace)
  const [switchingSlowly, setSwitchingSlowly] = useState(false)

  const setWorkspace = useCallback(
    (nextId: string, then?: () => void) => {
      if (nextId === workspaceId) {
        wanted.id = null
        askAsShown()
        setSwitchingSlowly(false)
        then?.()
        return
      }
      const apply = () => {
        setWorkspaceInStore(nextId)
        then?.()
      }
      const start = async () => {
        wanted.id = nextId
        const slow = setTimeout(() => wanted.id === nextId && setSwitchingSlowly(true), SLOW_SWITCH)
        const drawn = drawnFor(nextId)
        await queryClient.invalidateQueries({ queryKey: ['workspaces', nextId] }).catch(() => {})
        askAsFor(nextId)
        startTransition(() => router.refresh())
        await drawn
        // Without its access the page cannot be drawn: where the server did not send it, it is read before the change.
        const readable = await queryClient.ensureQueryData(workspaceQuery(nextId)).then(
          () => true,
          () => false,
        )
        clearTimeout(slow)
        if (wanted.id !== nextId) return
        wanted.id = null
        setSwitchingSlowly(false)
        if (readable) return apply()
        // A workspace that cannot be read takes the whole page with it, the forms of the person too. Whoever stays must
        // not have the next page drawn for it.
        askAsShown()
        beforeLeaving(apply, { inPlace: true, ofUserOnly: true })
      }
      // Whoever changes their mind while a switch is under way has agreed to the loss already.
      if (wanted.id !== null && wanted.id !== workspaceId) void start()
      else beforeLeaving(() => void start(), { inPlace: true, keepsUser: true })
    },
    [queryClient, router, setWorkspaceInStore, workspaceId],
  )
  return { setWorkspace, switchingSlowly }
}
