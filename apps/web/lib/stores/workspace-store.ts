import { create } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'

export const ALL_BRANDS = 'all' as const
export type BrandSelection = typeof ALL_BRANDS | string

interface WorkspaceState {
  workspaceId: string | null
  brandId: BrandSelection
  setWorkspace: (workspaceId: string | null) => void
  setBrand: (brandId: BrandSelection) => void
  reset: () => void
}

/** Current workspace and brand filter, persisted in localStorage across reloads. */
export const useWorkspaceStore = create<WorkspaceState>()(
  persist(
    (set, get) => ({
      workspaceId: null,
      brandId: ALL_BRANDS,
      setWorkspace: (workspaceId) => {
        if (get().workspaceId === workspaceId) return
        set({ workspaceId, brandId: ALL_BRANDS })
      },
      setBrand: (brandId) => set({ brandId }),
      reset: () => set({ workspaceId: null, brandId: ALL_BRANDS }),
    }),
    {
      name: 'dream-social:workspace',
      version: 1,
      storage: createJSONStorage(() => localStorage),
      partialize: (state) => ({ workspaceId: state.workspaceId, brandId: state.brandId }),
    },
  ),
)

/** Picks a valid workspace id: the stored one if the user still belongs to it, else the first. */
export function resolveWorkspaceId(stored: string | null, available: readonly { id: string }[]): string | null {
  if (stored && available.some((workspace) => workspace.id === stored)) return stored
  return available[0]?.id ?? null
}

/** Picks a valid brand selection: falls back to 'all' when the stored brand is not visible. */
export function resolveBrandSelection(stored: BrandSelection, available: readonly { id: string }[]): BrandSelection {
  if (stored === ALL_BRANDS) return ALL_BRANDS
  return available.some((brand) => brand.id === stored) ? stored : ALL_BRANDS
}
