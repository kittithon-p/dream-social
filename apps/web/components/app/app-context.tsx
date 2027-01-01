'use client'

import { useQuery, type UseQueryResult } from '@tanstack/react-query'
import { createContext, useContext } from 'react'

import { fetchMe } from '@/lib/api/hooks'
import { queryKeys } from '@/lib/api/query-keys'
import type { Brand, Me, MeWorkspace, User, WorkspaceAccess, WorkspaceDetail } from '@/lib/api/schemas'
import { DEFAULT_TIMEZONE, safeTimeZone } from '@/lib/datetime'
import { hasPermission } from '@/lib/permissions'
import type { BrandSelection } from '@/lib/stores/workspace-store'

export interface AppContextValue {
  me: Me
  user: User
  workspaces: MeWorkspace[]
  workspaceId: string
  workspaceSummary: MeWorkspace
  workspaceQuery: UseQueryResult<WorkspaceDetail>
  access: WorkspaceAccess | null
  brandsQuery: UseQueryResult<Brand[]>
  /** Brands visible to the caller (empty without brands.read). */
  brands: Brand[]
  brandSelection: BrandSelection
  selectedBrand: Brand | null
  /** Takes effect once the other workspace can be drawn; `then` runs right after. */
  setWorkspace: (workspaceId: string, then?: () => void) => void
  /** A chosen workspace is taking long to load. */
  switchingWorkspace?: boolean
  setBrand: (brand: BrandSelection) => void
  can: (permission: string) => boolean
}

export const AppContext = createContext<AppContextValue | null>(null)

export function useApp(): AppContextValue {
  const value = useContext(AppContext)
  if (!value) throw new Error('useApp must be used inside the authenticated app layout')
  return value
}

export function useCan(permission: string): boolean {
  const { access } = useApp()
  return hasPermission(access, permission)
}

/** Viewer time zone: user.timezone inside the app, the cached /me user elsewhere, else Asia/Bangkok. */
export function useViewerTimeZone(): string {
  const app = useContext(AppContext)
  const { data } = useQuery({ queryKey: queryKeys.me, queryFn: fetchMe, enabled: false })
  return safeTimeZone(app?.user.timezone ?? data?.user.timezone ?? DEFAULT_TIMEZONE)
}
