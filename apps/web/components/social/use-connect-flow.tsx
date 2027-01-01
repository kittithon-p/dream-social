'use client'

import { useIsMutating, useMutation, useQuery } from '@tanstack/react-query'
import { ExternalLink } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { contentApi } from '@/lib/api/content-endpoints'
import { platformAppsApi, platformAppsKey } from '@/lib/api/platform-apps'
import { canConnectProvider, providerLabel } from '@/lib/composer/capabilities'
import { errorMessage } from '@/lib/errors'
import { useLeft } from '@/lib/hooks/use-left'
import { familyOf, NO_APP_PROVIDERS } from '@/lib/pages/platform-apps'
import { CONNECT_MUTATION, isDirectProvider, isSafeAuthorizeUrl, type DirectProvider, type Reconnect } from '@/lib/pages/social'

import { ConnectBrand, useBrandOpen } from './connect-brand'
import { DirectConnectDialog } from './direct-connect-dialog'
import { SetupAppDialog, useGuide } from './setup-app-dialog'

/**
 * Everything about starting a connection: which platforms are ready, the guided set-up of a missing app, the direct
 * forms, and the line about switching logins before leaving for the platform.
 */
export function useConnectFlow({ registered, brandId, accountCounts }: { registered: readonly string[]; brandId: string; accountCounts: ReadonlyMap<string, number> }) {
  const { dict, t } = useI18n()
  const { workspaceId, can } = useApp()
  const apps = useQuery({ queryKey: platformAppsKey(workspaceId, 'workspace'), queryFn: () => platformAppsApi.list(workspaceId), enabled: can('social_accounts.manage'), retry: false })
  // `reconnect` is the account being connected again; a new account has none.
  const [direct, setDirect] = useState<{ provider: DirectProvider; reconnect?: Reconnect } | null>(null)
  const [setup, setSetup] = useState<string | null>(null)
  const [leaving, setLeaving] = useState<{ provider: string; url: string; brandId: string; reconnect?: Reconnect } | null>(null)

  const appOf = (provider: string) => apps.data?.apps.find((app) => app.family === familyOf(provider)) ?? null
  const needsNoApp = (provider: string) => (NO_APP_PROVIDERS as readonly string[]).includes(provider)
  const ready = (provider: string) => {
    if (needsNoApp(provider)) return true
    const app = appOf(provider)
    return app ? app.effective !== 'none' : canConnectProvider(provider, [...registered])
  }

  // Only the newest question counts: an answer that comes after the dialog was closed must not open it again, and one
  // that comes after the person went to another page or workspace must not take them away from there.
  const asked = useRef(0)
  const left = useLeft()
  useEffect(
    () => () => {
      asked.current += 1
    },
    [workspaceId],
  )
  const connect = useMutation({
    mutationKey: CONNECT_MUTATION,
    mutationFn: (target: { provider: string; brandId: string; reconnect?: Reconnect; ask: number }) => contentApi.socialAccounts.connectStart(workspaceId, target.provider, target.brandId),
    onSuccess: (result, target) => {
      // A sign-in that was begun and not followed simply expires.
      if (target.ask !== asked.current || left.current) return
      const { provider } = target
      if (!isSafeAuthorizeUrl(result.authorize_url)) {
        toast.error(dict.states.errorTitle)
        return
      }
      // A platform signs in whoever the browser is signed in as: say how to switch before leaving, when it matters.
      if (result.login_choice === 'log_out_first' || (accountCounts.get(provider) ?? 0) > 0) setLeaving({ ...target, url: result.authorize_url })
      else {
        toast.info(t(dict.socialAccounts.connect.redirecting, { platform: providerLabel(provider, dict) }))
        window.location.assign(result.authorize_url)
      }
    },
    onError: (error, target) => {
      if (target.ask === asked.current) toast.error(errorMessage(error, dict))
    },
  })
  // The server remembers one sign-in per browser, so the next one waits, also after its dialog was closed.
  const pending = useIsMutating({ mutationKey: CONNECT_MUTATION }) > 0
  const ask = (target: { provider: string; brandId: string; reconnect?: Reconnect }) => {
    asked.current += 1
    connect.mutate({ ...target, ask: asked.current })
  }
  const stay = () => {
    asked.current += 1
    setLeaving(null)
  }

  // The dialog about switching logins opens after a request, so the button that asked for it is remembered here.
  const opener = useRef<HTMLElement | null>(null)

  const start = (provider: string, reconnect?: Reconnect) => {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
    if (isDirectProvider(provider)) setDirect({ provider, reconnect })
    else ask({ provider, brandId: reconnect?.brandId ?? brandId, reconnect })
  }

  const dialogs = (
    <>
      {brandId ? <DirectConnectDialog provider={direct?.provider ?? null} brandId={direct?.reconnect?.brandId ?? brandId} reconnect={direct?.reconnect} onClose={() => setDirect(null)} /> : null}
      <SetupAppDialog
        family={setup ? familyOf(setup) : null}
        connectName={setup ? providerLabel(setup, dict) : undefined}
        onClose={() => setSetup(null)}
        onConnect={
          setup && brandId
            ? () => {
                const provider = setup
                setSetup(null)
                start(provider)
              }
            : undefined
        }
      />
      <Dialog open={leaving !== null} onOpenChange={(open) => (open ? undefined : stay())}>
        <DialogContent
          className="sm:max-w-md"
          onCloseAutoFocus={(event) => {
            if (!opener.current?.isConnected) return
            event.preventDefault()
            opener.current.focus()
          }}
        >
          {leaving ? (
            <Leaving
              provider={leaving.provider}
              url={leaving.url}
              brandId={leaving.brandId}
              account={leaving.reconnect?.name}
              pending={pending}
              // The sign-in address carries the brand, so another choice asks for another address.
              onBrand={leaving.reconnect ? undefined : (next) => ask({ provider: leaving.provider, brandId: next })}
              onClose={stay}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  )

  return { start, ready, needsNoApp, setUp: setSetup, canEdit: apps.data?.can_edit ?? false, known: apps.data !== undefined, appOf, pending, dialogs }
}

function Leaving({ provider, url, brandId, account, pending, onBrand, onClose }: { provider: string; url: string; brandId: string; account?: string; pending: boolean; onBrand?: (brandId: string) => void; onClose: () => void }) {
  const { dict, t } = useI18n()
  const guide = useGuide(familyOf(provider))
  const platform = providerLabel(provider, dict)
  const brandOpen = useBrandOpen(brandId)
  // Reconnecting needs the same login again; the advice for adding another account would lead away from it.
  const advice = account ? t(dict.platformApps.reconnectLogin, { account }) : (guide.switchLogin ?? t(dict.platformApps.switchLogin, { platform }))
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t(dict.platformApps.leavingTitle, { platform })}</DialogTitle>
        <DialogDescription>{advice}</DialogDescription>
      </DialogHeader>
      <ConnectBrand brandId={brandId} onChange={onBrand} disabled={pending} />
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose}>
          {dict.common.cancel}
        </Button>
        <Button type="button" disabled={pending || !brandOpen} onClick={() => window.location.assign(url)}>
          <ExternalLink aria-hidden />
          {t(dict.platformApps.continueTo, { platform })}
        </Button>
      </DialogFooter>
    </>
  )
}
