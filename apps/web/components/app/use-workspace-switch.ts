'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { startTransition, useCallback, useState } from 'react'

import { workspaceQuery } from '@/lib/api/queries'
import { askAsFor, askAsShown, useWorkspaceStore } from '@/lib/stores/workspace-store'
import { beforeLeaving, typedInWorkspace, type UnsavedForm } from '@/lib/unsaved'

import { drawnFor } from './choices'

/** A switch that takes longer than this shows that it is under way. */
const SLOW_SWITCH = 400
const nothing = (): ReadonlySet<UnsavedForm> => new Set()
/**
 * The workspace asked for last while a switch is under way, and what the person has agreed to lose for it. An earlier
 * choice that answers late is dropped.
 */
const wanted = { id: null as string | null, agreed: nothing() }

/** A later question about the same values, such as for a link or signing out, counts more than what was agreed to for the switch. */
export function askAgainOnArrival(): void {
  wanted.agreed = nothing()
}

/**
 * Typed values that the other workspace would take away are asked about at the choice, before anything is asked of the
 * server. The present screen then stays, and can be used, until the server has sent this page as the other workspace
 * shows it, and changes once. What was typed meanwhile is asked about before that change.
 */
export function useWorkspaceSwitch(workspaceId: string) {
  const queryClient = useQueryClient()
  const router = useRouter()
  const setWorkspaceInStore = useWorkspaceStore((state) => state.setWorkspace)
  const [switchingSlowly, setSwitchingSlowly] = useState(false)

  const setWorkspace = useCallback(
    (nextId: string, then?: () => void) => {
      const giveUp = () => {
        wanted.id = null
        askAsShown()
        setSwitchingSlowly(false)
      }
      if (nextId === workspaceId) {
        giveUp()
        then?.()
        return
      }
      const apply = () => {
        setWorkspaceInStore(nextId)
        then?.()
      }
      const start = async () => {
        wanted.id = nextId
        wanted.agreed = typedInWorkspace()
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
        const { agreed } = wanted
        // Whoever stays must not have the next page drawn for the other workspace.
        giveUp()
        // A workspace that cannot be read takes the whole page with it, the forms of the person too.
        beforeLeaving(apply, { inPlace: true, keepsUser: readable, agreed })
      }
      const underway = wanted.id !== null
      const asks = beforeLeaving(() => void start(), { inPlace: true, keepsUser: true, agreed: underway ? wanted.agreed : nothing() })
      // Whoever stays then gives up the earlier choice as well, and its answer must not come into this question.
      if (asks && underway) giveUp()
    },
    [queryClient, router, setWorkspaceInStore, workspaceId],
  )
  return { setWorkspace, switchingSlowly }
}
