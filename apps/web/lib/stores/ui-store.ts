import { create } from 'zustand'

import { readCookie, SIDEBAR_COOKIE, takeOverStored, writeCookie } from '@/lib/choices'

export interface UiState {
  sidebarCollapsed: boolean
  mobileNavOpen: boolean
  toggleSidebar: () => void
  setMobileNavOpen: (open: boolean) => void
}

const keep = (collapsed: boolean) => writeCookie(SIDEBAR_COOKIE, collapsed ? '1' : '0')

function initialCollapsed(): boolean {
  if (typeof window === 'undefined') return false
  const cookie = readCookie(SIDEBAR_COOKIE)
  const old = takeOverStored<Pick<UiState, 'sidebarCollapsed'>>('dream-social:ui')
  if (cookie !== undefined || !old) return cookie === '1'
  keep(old.sidebarCollapsed === true)
  return old.sidebarCollapsed === true
}

export const useUiStore = create<UiState>()((set, get) => ({
  sidebarCollapsed: initialCollapsed(),
  mobileNavOpen: false,
  toggleSidebar: () => {
    set((state) => ({ sidebarCollapsed: !state.sidebarCollapsed }))
    keep(get().sidebarCollapsed)
  },
  setMobileNavOpen: (mobileNavOpen) => set({ mobileNavOpen }),
}))
