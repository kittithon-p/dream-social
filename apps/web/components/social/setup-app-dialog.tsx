'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CircleCheck, ExternalLink, Plug, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { CopyButton } from '@/components/common/copy-button'
import { ErrorState, LoadingState } from '@/components/common/states'
import { WaitingText } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { platformAppsApi, platformAppsKey, type AppScope, type PlatformApp } from '@/lib/api/platform-apps'
import { unreadable } from '@/lib/api/query-state'
import { providerLabel } from '@/lib/composer/capabilities'
import { formatDateTime } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { CONSOLE_URLS } from '@/lib/pages/platform-consoles'

interface Guide {
  title?: string
  switchLogin?: string
  [step: string]: string | undefined
}

/** The steps written for one platform, if there are any yet. */
export function useGuide(family: string): { title: string | null; steps: string[]; switchLogin: string | null } {
  const { dict, t } = useI18n()
  const guide = (dict as unknown as { platformGuide?: Record<string, Guide> }).platformGuide?.[family]
  const steps = Array.from({ length: 6 }, (_, index) => guide?.[`step${index + 1}`]).filter((step): step is string => Boolean(step))
  return { title: guide?.title ?? null, steps: steps.length > 0 ? steps : [t(dict.platformApps.genericStep1), dict.platformApps.genericStep2, dict.platformApps.genericStep3], switchLogin: guide?.switchLogin ?? null }
}

/** The addresses the platform sends people back to, each with its copy button. */
function Callbacks({ uris }: { uris: readonly string[] }) {
  const { dict } = useI18n()
  return (
    <div className="mt-2 grid gap-2">
      {uris.map((uri) => (
        <div key={uri} className="grid gap-1">
          <span className="text-xs font-medium">{dict.platformApps.callback}</span>
          <div className="flex items-start gap-2">
            <code dir="ltr" className="min-w-0 flex-1 rounded bg-muted px-2 py-1.5 font-mono text-xs break-all">
              {uri}
            </code>
            <CopyButton value={uri} />
          </div>
        </div>
      ))}
      {uris.some((uri) => !uri.startsWith('https://')) ? <p className="text-xs text-warning-subtle-foreground">{dict.platformApps.needsHttps}</p> : null}
    </div>
  )
}

/** Guided entry of the keys of a platform app: what to do there, the address to paste, the two keys, check, connect. */
export function SetupAppDialog({ family, onClose, onConnect, connectName }: { family: string | null; onClose: () => void; onConnect?: () => void; connectName?: string }) {
  return (
    <Dialog open={family !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">{family ? <Setup key={family} family={family} onClose={onClose} onConnect={onConnect} connectName={connectName} /> : null}</DialogContent>
    </Dialog>
  )
}

function Setup({ family, onClose, onConnect, connectName }: { family: string; onClose: () => void; onConnect?: () => void; connectName?: string }) {
  const { dict, t } = useI18n()
  const { workspaceId, user } = useApp()
  const copy = dict.platformApps
  const guide = useGuide(family)
  const id = useId()
  const [scope, setScope] = useState<AppScope>('workspace')
  const query = useQuery({ queryKey: platformAppsKey(workspaceId, scope), queryFn: () => platformAppsApi.list(workspaceId, scope) })
  const app = query.data?.apps.find((entry) => entry.family === family) ?? null
  const name = app ? app.providers.map((p) => providerLabel(p, dict)).join(' + ') : providerLabel(family, dict)
  return (
    <>
      <DialogHeader>
        <DialogTitle>{guide.title ?? t(copy.title, { platform: name })}</DialogTitle>
        <DialogDescription>{copy.intro}</DialogDescription>
      </DialogHeader>
      {user.is_super_admin ? (
        <fieldset className="grid gap-1.5 text-sm">
          <legend className="mb-1 font-medium">{copy.scope}</legend>
          {(['workspace', 'installation'] as const).map((value) => (
            <label key={value} className="flex items-center gap-2">
              <input type="radio" name={`${id}-scope`} className="size-4 accent-[var(--primary)]" checked={scope === value} onChange={() => setScope(value)} />
              {copy.scopes[value]}
            </label>
          ))}
        </fieldset>
      ) : null}
      {CONSOLE_URLS[family] ? (
        <a href={CONSOLE_URLS[family]} target="_blank" rel="noopener noreferrer" className={buttonVariants({ variant: 'outline', size: 'sm', className: 'w-fit' })}>
          <ExternalLink aria-hidden />
          {t(copy.openConsole, { platform: name })}
        </a>
      ) : null}
      {/* The address to paste belongs to the step that asks for it; a platform whose steps do not name it gets it after. */}
      <ol className="list-decimal space-y-2 ps-5 text-sm">
        {guide.steps.map((step, index) => (
          <li key={index} className="break-words">
            {step.includes('{callback}') ? (
              <>
                {step.replace(/[:：]?\s*\{callback\}/, '')}
                {app ? <Callbacks uris={app.redirect_uris} /> : null}
              </>
            ) : (
              step
            )}
          </li>
        ))}
      </ol>
      {app && !guide.steps.some((step) => step.includes('{callback}')) ? <Callbacks uris={app.redirect_uris} /> : null}
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : app ? (
        scope === 'workspace' && query.data.workspace_apps_allowed === false ? (
          <p className="rounded-md border border-border bg-muted/40 px-3 py-2 text-sm">{dict.errors.codes.workspace_apps_off}</p>
        ) : (
        <KeysForm key={scope} app={app} scope={scope} name={name} connectName={connectName ?? name} onClose={onClose} onConnect={onConnect} />
        )
      ) : (
        <p className="text-sm text-muted-foreground">{copy.unknownPlatform}</p>
      )}
    </>
  )
}

function KeysForm({ app, scope, name, connectName, onClose, onConnect }: { app: PlatformApp; scope: AppScope; name: string; connectName: string; onClose: () => void; onConnect?: () => void }) {
  const { dict, t, locale } = useI18n()
  const { workspaceId, user } = useApp()
  const copy = dict.platformApps
  const id = useId()
  const queryClient = useQueryClient()
  const [clientId, setClientId] = useState(app.own?.client_id ?? '')
  const [secret, setSecret] = useState('')
  const [version, setVersion] = useState(app.own?.version ?? '')
  const [configId, setConfigId] = useState(app.own?.config_id ?? '')
  const [removing, setRemoving] = useState(false)
  const [erase, setErase] = useState(false)
  const [audited, setAudited] = useState(app.own?.tiktok_audited ?? false)
  const [analytics, setAnalytics] = useState(app.own?.youtube_analytics_approved ?? false)
  const [result, setResult] = useState<{ checked: boolean; reason: string; accounts: number; secretDiffers: boolean } | null>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'platform-apps'] })
  // A different app needs its secret; the saved one is kept when the box is left empty for the same app.
  const secretNeeded = !app.own || clientId.trim() !== app.own.client_id
  const save = useMutation({
    // The secret goes with the finished request; after a failure it stays in its box, and the reason is shown.
    gcTime: 0,
    onSettled: (_saved, error): void => (error ? undefined : save.reset()),
    mutationFn: () =>
      platformAppsApi.save(workspaceId, scope, app.family, {
        client_id: clientId.trim(),
        ...(secret ? { client_secret: secret } : {}),
        ...(version.trim() ? { version: version.trim() } : {}),
        ...(configId.trim() ? { config_id: configId.trim() } : {}),
        ...(app.family === 'tiktok' ? { tiktok_audited: audited } : {}),
        ...(app.family === 'youtube' ? { youtube_analytics_approved: analytics } : {}),
      }),
    onSuccess: async (saved) => {
      setSecret('')
      setResult({ checked: saved.checked, reason: saved.reason, accounts: saved.accounts_on_old, secretDiffers: saved.environment_secret_differs })
      await refresh()
      await queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'capabilities'] })
    },
  })
  const remove = useMutation({
    mutationFn: () => platformAppsApi.remove(workspaceId, scope, app.family, erase),
    onSuccess: async (removed) => {
      setRemoving(false)
      toast.success(copy.removed, removed.accounts_need_reconnect > 0 ? { description: t(copy.reconnectCount, { count: removed.accounts_need_reconnect }), duration: 8000 } : undefined)
      await refresh()
      onClose()
    },
    onError: (error) => {
      setRemoving(false)
      toast.error(errorMessage(error, dict))
    },
  })
  const inUse = app.effective !== 'none' && !app.own ? copy.sources[app.effective] : null
  return (
    <form
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      {inUse ? <p className="rounded-md border border-border bg-muted/40 px-3 py-2 text-sm">{inUse}</p> : null}
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-client`}>{copy.clientId}</Label>
        <Input id={`${id}-client`} dir="ltr" autoComplete="off" spellCheck={false} value={clientId} required onChange={(event) => setClientId(event.target.value)} />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-secret`}>{copy.secret}</Label>
        <Input id={`${id}-secret`} type="password" autoComplete="new-password" value={secret} required={secretNeeded} aria-describedby={`${id}-saved`} onChange={(event) => setSecret(event.target.value)} />
        <p id={`${id}-saved`} className="text-xs text-muted-foreground">
          {app.own?.secret_saved_at ? t(copy.savedOn, { date: formatDateTime(app.own.secret_saved_at, { locale, timeZone: user.timezone }) }) : copy.secretHint}
        </p>
      </div>
      {app.family === 'meta' || app.family === 'linkedin' ? (
        <details className="text-sm">
          <summary className="cursor-pointer text-muted-foreground">{copy.advanced}</summary>
          <div className="mt-2 grid gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-version`}>{copy.version}</Label>
              <Input id={`${id}-version`} dir="ltr" value={version} onChange={(event) => setVersion(event.target.value)} />
            </div>
            {app.family === 'meta' ? (
              <div className="grid gap-1.5">
                <Label htmlFor={`${id}-config`}>{copy.configId}</Label>
                <Input id={`${id}-config`} dir="ltr" inputMode="numeric" maxLength={32} value={configId} onChange={(event) => setConfigId(event.target.value)} />
              </div>
            ) : null}
          </div>
        </details>
      ) : null}
      {app.family === 'tiktok' || app.family === 'youtube' ? (
        <div className="flex items-start gap-2">
          <Checkbox id={`${id}-approved`} checked={app.family === 'tiktok' ? audited : analytics} onCheckedChange={(value) => (app.family === 'tiktok' ? setAudited(value === true) : setAnalytics(value === true))} />
          <Label htmlFor={`${id}-approved`} className="text-sm leading-snug font-normal">
            {app.family === 'tiktok' ? copy.tiktokAudited : copy.youtubeApproved}
          </Label>
        </div>
      ) : null}
      {save.isError ? (
        <p role="alert" className="rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2 text-sm text-destructive-subtle-foreground">
          {errorMessage(save.error, dict)}
        </p>
      ) : null}
      {result ? (
        <div role="status" className="grid gap-1 rounded-md border border-success/40 bg-success-subtle px-3 py-2 text-sm text-success-subtle-foreground">
          <p className="flex items-center gap-2 font-medium">
            <CircleCheck className="size-4 shrink-0" aria-hidden />
            {result.checked ? copy.checked : result.reason === 'unreachable' ? copy.unreachable : copy.checkLater}
          </p>
          {result.secretDiffers ? <p>{copy.secretDiffers}</p> : null}
          {result.accounts > 0 ? <p>{t(copy.reconnectCount, { count: result.accounts })}</p> : null}
        </div>
      ) : null}
      {removing ? (
        <div role="alert" className="grid gap-2 rounded-md border border-destructive/30 px-3 py-3 text-sm">
          <p className="font-medium">{t(copy.removeTitle, { platform: name })}</p>
          <p>{copy.removeBody}</p>
          <div className="flex items-start gap-2">
            <Checkbox id={`${id}-erase`} checked={erase} onCheckedChange={(value) => setErase(value === true)} />
            <Label htmlFor={`${id}-erase`} className="text-sm leading-snug font-normal">
              {t(copy.erase, { count: app.own?.accounts ?? 0 })}
            </Label>
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" size="sm" variant="outline" onClick={() => setRemoving(false)}>
              {dict.common.cancel}
            </Button>
            <Button type="button" size="sm" variant="destructive" disabled={remove.isPending} onClick={() => remove.mutate()}>
              <Trash2 aria-hidden />
              {copy.remove}
            </Button>
          </div>
        </div>
      ) : null}
      <div className="flex flex-wrap justify-end gap-2">
        {app.own ? (
          <Button type="button" variant="ghost" size="sm" className="me-auto text-destructive hover:text-destructive" onClick={() => setRemoving(true)}>
            <Trash2 aria-hidden />
            {copy.remove}
          </Button>
        ) : null}
        <Button type="submit" variant={result && onConnect ? 'outline' : 'default'} disabled={save.isPending}>
          <WaitingText pending={save.isPending} label={copy.checking}>{copy.save}</WaitingText>
        </Button>
        {result && onConnect ? (
          <Button type="button" onClick={onConnect}>
            <Plug aria-hidden />
            {t(copy.connectNow, { platform: connectName })}
          </Button>
        ) : null}
      </div>
    </form>
  )
}
