'use client'

import { createContext, useContext, useSyncExternalStore } from 'react'

import { NO_CHOICES, type Choices } from '@/lib/choices'
import { useUiStore } from '@/lib/stores/ui-store'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'

/** What the server drew the page with: React asks for it while it takes over that page, and never after. */
const DrawnWith = createContext<Choices>(NO_CHOICES)

export function ChoicesProvider({ value, children }: { value: Choices; children: React.ReactNode }) {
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
