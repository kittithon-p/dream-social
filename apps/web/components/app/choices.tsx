'use client'

import { usePathname } from 'next/navigation'
import { createContext, useContext, useEffect, useSyncExternalStore } from 'react'

import { NO_CHOICES, type Choices } from '@/lib/choices'
import { useUiStore } from '@/lib/stores/ui-store'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'

/** What the server drew the page with: React asks for it while it takes over that page, and never after. */
const DrawnWith = createContext<Choices>(NO_CHOICES)

/** Longer than the server's reads may take; past it a switch goes on without the server's drawing. */
const DRAW_LIMIT = 8_000
const waiting = new Set<(drawn: string | null | 'left') => void>()

/** Resolves when the server has drawn this frame for that workspace, or when the person has gone to another page. */
export function drawnFor(workspaceId: string): Promise<void> {
  return new Promise((resolve) => {
    const done = () => {
      clearTimeout(timer)
      waiting.delete(listen)
      resolve()
    }
    const listen = (drawn: string | null) => (drawn === workspaceId || drawn === 'left') && done()
    const timer = setTimeout(done, DRAW_LIMIT)
    waiting.add(listen)
  })
}

export function ChoicesProvider({ value, children }: { value: Choices; children: React.ReactNode }) {
  const path = usePathname()
  useEffect(() => waiting.forEach((listen) => listen(value.workspaceId)), [value])
  useEffect(() => waiting.forEach((listen) => listen('left')), [path])
  return <DrawnWith.Provider value={value}>{children}</DrawnWith.Provider>
}

export function useChosenWorkspaceId(): string | null {
  const drawn = useContext(DrawnWith)
  return useSyncExternalStore(useWorkspaceStore.subscribe, () => useWorkspaceStore.getState().workspaceId, () => drawn.workspaceId)
}

export function useChosenBrandId(): string {
  const drawn = useContext(DrawnWith)
  return useSyncExternalStore(useWorkspaceStore.subscribe, () => useWorkspaceStore.getState().brandId, () => drawn.brandId)
}

export function useSidebarCollapsed(): boolean {
  const drawn = useContext(DrawnWith)
  return useSyncExternalStore(useUiStore.subscribe, () => useUiStore.getState().sidebarCollapsed, () => drawn.sidebarCollapsed)
}
