import { create } from 'zustand'

import {
  ALL_BRANDS,
  encodeWorkspaceChoice,
  parseWorkspaceChoice,
  readCookie,
  removeCookie,
  takeOverStored,
  WORKSPACE_COOKIE,
  writeCookie,
  type BrandSelection,
  type Choices,
} from '@/lib/choices'

export { ALL_BRANDS, resolveBrandSelection, resolveWorkspaceId, type BrandSelection } from '@/lib/choices'

type Chosen = Pick<Choices, 'workspaceId' | 'brandId'>

export interface WorkspaceState extends Chosen {
  setWorkspace: (workspaceId: string | null) => void
  setBrand: (brandId: BrandSelection) => void
  reset: () => void
}

const isChoice = ({ workspaceId, brandId }: Chosen) => workspaceId !== null || brandId !== ALL_BRANDS

function keep(chosen: Chosen): void {
  if (isChoice(chosen)) writeCookie(WORKSPACE_COOKIE, encodeWorkspaceChoice(chosen.workspaceId, chosen.brandId))
  else removeCookie(WORKSPACE_COOKIE)
}

function initial(): Chosen {
  if (typeof window === 'undefined') return { workspaceId: null, brandId: ALL_BRANDS }
  const cookie = readCookie(WORKSPACE_COOKIE)
  const old = takeOverStored<Chosen>('dream-social:workspace')
  if (cookie !== undefined || !old) return parseWorkspaceChoice(cookie)
  const taken = parseWorkspaceChoice(encodeWorkspaceChoice(old.workspaceId ?? null, old.brandId ?? ALL_BRANDS))
  keep(taken)
  return taken
}

/** Current workspace and brand filter, kept in a cookie so that the server draws the page with them. */
export const useWorkspaceStore = create<WorkspaceState>()((set, get) => ({
  ...initial(),
  setWorkspace: (workspaceId) => {
    if (get().workspaceId === workspaceId) return
    set({ workspaceId, brandId: ALL_BRANDS })
    keep(get())
  },
  setBrand: (brandId) => {
    set({ brandId })
    keep(get())
  },
  reset: () => {
    set({ workspaceId: null, brandId: ALL_BRANDS })
    keep(get())
  },
}))

/** Has the server draw the next answer for another workspace, while this tab still shows the one it has. */
export function askAsFor(workspaceId: string): void {
  keep({ workspaceId, brandId: ALL_BRANDS })
}

/** Back to what this tab shows. */
export function askAsShown(): void {
  keep(useWorkspaceStore.getState())
}

// The tab in front decides what the server draws next; each tab keeps its own choice while it is open.
if (typeof window !== 'undefined') {
  window.addEventListener('focus', () => {
    const chosen = useWorkspaceStore.getState()
    if (isChoice(chosen)) keep(chosen)
  })
}
