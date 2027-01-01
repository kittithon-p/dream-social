'use client'

import { useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from 'react'

import { ErrorState } from '@/components/common/states'
import { BillingBanner } from '@/components/billing/billing-banner'
import { useI18n } from '@/components/providers/i18n-provider'
import { useBrands, useMe, useWorkspaceDetail } from '@/lib/api/hooks'
import { isApiError } from '@/lib/api/client'
import { markAppShown, newDocument, redirectToLogin } from '@/lib/auth-redirect'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import { accessState, hasPermission } from '@/lib/permissions'
import { watchSession } from '@/lib/session-signal'
import {
  resolveBrandSelection,
  resolveWorkspaceId,
  useWorkspaceStore,
  type BrandSelection,
} from '@/lib/stores/workspace-store'

import { AppContext, type AppContextValue } from './app-context'
import { useChosenBrandId, useChosenWorkspaceId } from './choices'
import { NoWorkspace } from './no-workspace'
import { Sidebar } from './sidebar'
import { StaleNotice } from './stale-notice'
import { Topbar } from './topbar'
import { UnsavedGuard } from './unsaved-guard'
import { useWorkspaceSwitch } from './use-workspace-switch'

const NEVER = () => () => {}
/** False on the page the server drew and until React has taken it over: before that, a click or a key would be lost. */
const useTakenOver = () => useSyncExternalStore(NEVER, () => true, () => false)

function FullPageStatus({ label }: { label: string }) {
  return (
    <div role="status" aria-live="polite" className="flex min-h-dvh items-center justify-center gap-3 text-sm text-muted-foreground">
      <Loader2 className="size-5 animate-spin text-primary" aria-hidden />
      {label}
    </div>
  )
}

function RedirectToLogin({ expired, label }: { expired: boolean; label: string }) {
  useEffect(() => {
    redirectToLogin(expired ? 'expired' : undefined)
  }, [expired])
  return <FullPageStatus label={label} />
}

/**
 * A tab belongs to the person it was opened for. Somebody else, or a sign-out, gets a new document at once: when another
 * tab says so, and also when only an answer of the server does.
 */
function useOnePerson(userId: string | undefined): boolean {
  const [owner, setOwner] = useState(userId)
  if (!owner && userId) setOwner(userId)
  const changed = Boolean(owner && userId && owner !== userId)
  useEffect(() => markAppShown(), [])
  useEffect(() => {
    if (changed) newDocument()
  }, [changed])
  // What one person has open, such as recovery codes, goes at once when another tab signs out or signs in as somebody else.
  useEffect(() => (owner ? watchSession(owner, newDocument) : undefined), [owner])
  return !changed
}

/** Auth guard + workspace resolution + app chrome. Every page under app/(app) renders inside it. */
export function AppShell({ children }: { children: React.ReactNode }) {
  const { dict } = useI18n()
  const meQuery = useMe()
  const storedWorkspaceId = useChosenWorkspaceId()
  const samePerson = useOnePerson(meQuery.data?.user.id)

  if (meQuery.isPending || !samePerson) return <FullPageStatus label={dict.common.loading} />
  if (unreadable(meQuery)) {
    if (isApiError(meQuery.error) && meQuery.error.status === 401) {
      return <RedirectToLogin expired={meQuery.error.code === 'session_expired'} label={dict.states.redirecting} />
    }
    return (
      <main className="mx-auto flex min-h-dvh max-w-lg items-center px-6">
        <ErrorState error={meQuery.error} onRetry={() => void meQuery.refetch()} className="w-full" />
      </main>
    )
  }
  const me = meQuery.data
  const workspaceId = resolveWorkspaceId(storedWorkspaceId, me.workspaces)
  if (!workspaceId) return <NoWorkspaceScreen me={me} />
  return (
    <WorkspaceScope me={me} workspaceId={workspaceId}>
      {children}
    </WorkspaceScope>
  )
}

function NoWorkspaceScreen({ me }: { me: AppContextValue['me'] }) {
  const takenOver = useTakenOver()
  return (
    <div inert={!takenOver}>
      <NoWorkspace me={me} />
    </div>
  )
}

function WorkspaceScope({ me, workspaceId, children }: { me: AppContextValue['me']; workspaceId: string; children: React.ReactNode }) {
  const { dict } = useI18n()
  const queryClient = useQueryClient()
  const setBrandInStore = useWorkspaceStore((state) => state.setBrand)
  const storedBrand = useChosenBrandId()

  const workspaceQuery = useWorkspaceDetail(workspaceId)
  const access = workspaceQuery.data?.access ?? null
  const canReadBrands = hasPermission(access, 'brands.read')
  const brandsQuery = useBrands(workspaceId, canReadBrands)
  const brands = useMemo(() => (canReadBrands ? (brandsQuery.data ?? []) : []), [brandsQuery.data, canReadBrands])
  const activeBrands = useMemo(() => brands.filter((brand) => brand.status === 'active'), [brands])
  const brandSelection = resolveBrandSelection(storedBrand, activeBrands)
  const workspaceSummary = me.workspaces.find((workspace) => workspace.id === workspaceId) ?? me.workspaces[0]

  const { setWorkspace, switchingSlowly } = useWorkspaceSwitch(workspaceId)
  const setBrand = useCallback((next: BrandSelection) => setBrandInStore(next), [setBrandInStore])
  const can = useCallback((permission: string) => hasPermission(access, permission), [access])

  const value = useMemo<AppContextValue | null>(() => {
    if (!workspaceSummary) return null
    return {
      me,
      user: me.user,
      workspaces: me.workspaces,
      workspaceId,
      workspaceSummary,
      workspaceQuery,
      access,
      brandsQuery,
      brands,
      brandSelection,
      selectedBrand: brandSelection === 'all' ? null : (brands.find((brand) => brand.id === brandSelection) ?? null),
      setWorkspace,
      switchingWorkspace: switchingSlowly,
      setBrand,
      can,
    }
  }, [access, brandSelection, brands, brandsQuery, can, me, setBrand, setWorkspace, switchingSlowly, workspaceId, workspaceQuery, workspaceSummary])

  if (!value) return null
  // Pages and the menu decide from the permissions, so neither is drawn until the server has answered.
  const state = accessState(workspaceQuery)
  if (state === 'loading') return <FullPageStatus label={dict.common.loading} />
  if (state === 'error') {
    return (
      <main className="mx-auto flex min-h-dvh max-w-lg items-center px-6">
        <ErrorState
          error={workspaceQuery.error}
          onRetry={() => {
            void queryClient.invalidateQueries({ queryKey: queryKeys.me })
            void workspaceQuery.refetch()
          }}
          className="w-full"
        />
      </main>
    )
  }
  return (
    <AppContext.Provider value={value}>
      <ShellChrome>{children}</ShellChrome>
    </AppContext.Provider>
  )
}

function ShellChrome({ children }: { children: React.ReactNode }) {
  const { dict } = useI18n()
  const takenOver = useTakenOver()
  return (
    <div className="flex min-h-dvh bg-background" inert={!takenOver}>
      <a
        href="#main-content"
        className="sr-only z-50 rounded-md bg-primary px-4 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-1/2 focus:-translate-x-1/2"
      >
        {dict.common.skipToContent}
      </a>
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        <Topbar />
        <BillingBanner />
        <StaleNotice />
        <main id="main-content" tabIndex={-1} className="flex-1 px-4 py-6 outline-none sm:px-6 lg:px-8 lg:py-8">
          <div className="mx-auto w-full max-w-6xl">{children}</div>
        </main>
      </div>
      <UnsavedGuard />
    </div>
  )
}
