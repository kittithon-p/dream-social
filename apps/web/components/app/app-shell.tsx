'use client'

import { useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { startTransition, useCallback, useEffect, useMemo, useState, useSyncExternalStore } from 'react'

import { ErrorState } from '@/components/common/states'
import { BillingBanner } from '@/components/billing/billing-banner'
import { useI18n } from '@/components/providers/i18n-provider'
import { useBrands, useMe, useWorkspaceDetail } from '@/lib/api/hooks'
import { isApiError } from '@/lib/api/client'
import { redirectToLogin } from '@/lib/auth-redirect'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import { accessState, hasPermission } from '@/lib/permissions'
import { watchSession } from '@/lib/session-signal'
import {
  askAsFor,
  askAsShown,
  resolveBrandSelection,
  resolveWorkspaceId,
  useWorkspaceStore,
  type BrandSelection,
} from '@/lib/stores/workspace-store'
import { beforeLeaving, releaseUnsaved } from '@/lib/unsaved'

import { AppContext, type AppContextValue } from './app-context'
import { drawnFor, useChosenBrandId, useChosenWorkspaceId } from './choices'
import { NoWorkspace } from './no-workspace'
import { Sidebar } from './sidebar'
import { StaleNotice } from './stale-notice'
import { Topbar } from './topbar'
import { UnsavedGuard } from './unsaved-guard'

/** A switch that takes longer than this shows that it is under way. */
const SLOW_SWITCH = 400
/** The workspace asked for last: an earlier choice that answers late is dropped. */
const wanted = { id: null as string | null }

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

/** What one person has open, such as recovery codes, goes at once when another tab signs out or signs in as somebody else. */
function useSessionWatch(userId: string | undefined) {
  useEffect(() => {
    if (!userId) return
    return watchSession(userId, () => {
      releaseUnsaved()
      window.location.reload()
    })
  }, [userId])
}

/** Auth guard + workspace resolution + app chrome. Every page under app/(app) renders inside it. */
export function AppShell({ children }: { children: React.ReactNode }) {
  const { dict } = useI18n()
  const meQuery = useMe()
  const storedWorkspaceId = useChosenWorkspaceId()
  useSessionWatch(meQuery.data?.user.id)

  if (meQuery.isPending) return <FullPageStatus label={dict.common.loading} />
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
    // The second line of defence when the signal of the other tab was missed.
    <WorkspaceScope key={me.user.id} me={me} workspaceId={workspaceId}>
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
  const router = useRouter()
  const setWorkspaceInStore = useWorkspaceStore((state) => state.setWorkspace)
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

  const [switchingSlowly, setSwitchingSlowly] = useState(false)
  // The present screen stays until the server has sent this page as the other workspace shows it, and then changes once.
  const setWorkspace = useCallback(
    (nextId: string, then?: () => void) => {
      wanted.id = nextId
      if (nextId === workspaceId) {
        askAsShown()
        setSwitchingSlowly(false)
        then?.()
        return
      }
      const slow = setTimeout(() => wanted.id === nextId && setSwitchingSlowly(true), SLOW_SWITCH)
      const arrived = drawnFor(nextId)
      void queryClient
        .invalidateQueries({ queryKey: ['workspaces', nextId] })
        .catch(() => {})
        .then(() => {
          askAsFor(nextId)
          startTransition(() => router.refresh())
          return arrived
        })
        .then(() => {
          clearTimeout(slow)
          if (wanted.id !== nextId) return
          setSwitchingSlowly(false)
          // Whoever stays after the question must not have the next page drawn for the other workspace.
          askAsShown()
          beforeLeaving(
            () => {
              setWorkspaceInStore(nextId)
              then?.()
            },
            // A workspace that cannot be read takes the whole page with it, the forms of the person too.
            { inPlace: true, keepsUser: queryClient.getQueryData(queryKeys.workspace(nextId)) !== undefined },
          )
        })
    },
    [queryClient, router, setWorkspaceInStore, workspaceId],
  )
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
