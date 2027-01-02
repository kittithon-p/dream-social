'use client'

import { useMutation, useQuery } from '@tanstack/react-query'
import { ShieldAlert } from 'lucide-react'
import { useSearchParams } from 'next/navigation'
import { useEffect, useMemo, useState } from 'react'

import { Waiting } from '@/components/common/waiting'
import { roleName } from '@/lib/pages/roles'
import { Field, FormError } from '@/components/common/field'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { isApiError } from '@/lib/api/client'
import { useMe } from '@/lib/api/hooks'
import { oauthApi, type ConsentData, type ConsentWorkspace, type Decision, type ScopeOption } from '@/lib/api/oauth'
import { unreadable } from '@/lib/api/query-state'
import { useTakenOver } from '@/lib/hooks/use-taken-over'
import { redirectToLogin } from '@/lib/auth-redirect'
import { errorMessage } from '@/lib/errors'
import { authorizeParams, initialScopes, isSafeRedirect, redirectDestination } from '@/lib/pages/consent'
import { consentQuery } from '@/lib/api/queries'

export function ConsentView() {
  const { dict } = useI18n()
  const search = useSearchParams()
  const params = useMemo(() => authorizeParams(search), [search])
  // Signing in can lead straight here: the other tabs learn who it is now.
  useMe()
  const query = useQuery({ ...consentQuery(params), refetchOnWindowFocus: false })
  const expired = isApiError(query.error) && query.error.status === 401
  useEffect(() => {
    if (expired) redirectToLogin()
  }, [expired])

  if (query.isPending || expired) return <LoadingState rows={6} />
  if (unreadable(query)) return <ConsentError error={query.error} onRetry={() => void query.refetch()} />
  if (query.data.workspaces.length === 0) return <p className="text-sm text-muted-foreground">{dict.oauthConsent.noWorkspace}</p>
  return <ConsentForm data={query.data} />
}

/** The server only offers redirect_to when the redirect URI is registered; the user chooses to go back. */
function ConsentError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const { dict } = useI18n()
  const redirectTo = isApiError(error) ? error.details.redirect_to : undefined
  const invalid = isApiError(error) && error.status === 400
  return (
    <div className="space-y-4">
      <h1 className="text-xl font-semibold">{dict.oauthConsent.invalidTitle}</h1>
      {invalid ? <FormError message={error.message} /> : <ErrorState error={error} onRetry={onRetry} />}
      {redirectTo && isSafeRedirect(redirectTo) ? (
        <a href={redirectTo} className={buttonVariants({ variant: 'outline' })}>
          {dict.oauthConsent.returnToApp}
        </a>
      ) : null}
    </div>
  )
}

function ConsentForm({ data }: { data: ConsentData }) {
  const { dict, t } = useI18n()
  const copy = dict.oauthConsent
  const [workspaceId, setWorkspaceId] = useState(data.workspaces[0]?.id ?? '')
  const workspace = data.workspaces.find((entry) => entry.id === workspaceId) ?? data.workspaces[0]
  const app = data.client.client_name.trim() || copy.unnamedApp
  const [leaving, setLeaving] = useState(false)
  const decide = useMutation({
    mutationFn: (decision: Decision) => oauthApi.decide(data.params, decision),
    onSuccess: ({ redirect_to }) => {
      if (!isSafeRedirect(redirect_to)) return
      setLeaving(true)
      window.location.assign(redirect_to)
    },
  })
  const busy = decide.isPending || leaving
  // Before that the browser would send the form itself and lose the request the other program came with.
  const takenOver = useTakenOver()

  return (
    <div className="space-y-6" inert={!takenOver}>
      <header className="space-y-2">
        <h1 className="text-xl font-semibold">{copy.title}</h1>
        <p className="text-sm break-words">{t(copy.intro, { app })}</p>
        <p className="text-sm text-muted-foreground">
          {copy.destination} <span className="font-mono font-semibold break-all text-foreground">{redirectDestination(data.redirect_uri)}</span>
        </p>
      </header>
      {data.client.created_via !== 'static' ? (
        <p className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">{copy.dynamicWarning}</p>
      ) : null}
      <Field label={copy.workspace}>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={workspaceId} disabled={busy} onChange={(event) => setWorkspaceId(event.target.value)}>
            {data.workspaces.map((entry) => (
              <NativeSelectOption key={entry.id} value={entry.id}>
                {entry.name} · {roleName({ key: entry.role_key, name: entry.role_name }, dict.roleNames)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <FormError message={decide.isError ? errorMessage(decide.error, dict) : null} />
      {leaving ? (
        <p role="status" className="text-sm">{copy.redirecting}</p>
      ) : null}
      {workspace ? <Grant key={workspace.id} workspace={workspace} busy={busy} onDecide={(decision) => decide.mutate(decision)} /> : null}
    </div>
  )
}

function Grant({ workspace, busy, onDecide }: { workspace: ConsentWorkspace; busy: boolean; onDecide: (decision: Decision) => void }) {
  const { dict } = useI18n()
  const copy = dict.oauthConsent
  const [scopes, setScopes] = useState(() => initialScopes(workspace))
  const [brandIds, setBrandIds] = useState(() => workspace.brands.map((brand) => brand.id))
  const [allBrands, setAllBrands] = useState(false)
  const toggle = (values: string[], value: string, on: boolean) => (on ? [...values, value] : values.filter((entry) => entry !== value))
  const needBrand = !allBrands && brandIds.length === 0
  const needScope = scopes.length === 0
  const risky = workspace.scopes.some((option) => option.high_impact && scopes.includes(option.scope))
  const labels = copy.scopes as Record<string, string>
  const reasons = copy.scopeReasons as Record<string, string>
  const reason = (option: ScopeOption) => reasons[option.reason_code] ?? (!option.requested ? reasons.not_requested : !option.allowed ? reasons.role_lacks_permission : option.high_impact ? reasons.high_impact : null)

  return (
    <form
      method="post"
      className="space-y-6"
      onSubmit={(event) => {
        event.preventDefault()
        if (!needBrand && !needScope) onDecide({ approve: true, workspace_id: workspace.id, brand_ids: allBrands ? null : brandIds, scopes })
      }}
    >
      <fieldset className="space-y-2" disabled={busy}>
        <legend className="mb-1 text-sm font-semibold">{copy.brands}</legend>
        {workspace.brands.map((brand) => (
          <label key={brand.id} className="flex items-center gap-2 text-sm">
            <Checkbox checked={allBrands || brandIds.includes(brand.id)} disabled={allBrands || busy} onCheckedChange={(value) => setBrandIds((current) => toggle(current, brand.id, value === true))} />
            <bdi>{brand.name}</bdi>
          </label>
        ))}
        <label className="flex items-center gap-2 border-t border-border pt-2 text-sm">
          <Checkbox checked={allBrands} disabled={busy} onCheckedChange={(value) => setAllBrands(value === true)} />
          {copy.allBrands}
        </label>
        {needBrand ? <p className="text-sm text-destructive">{copy.needBrand}</p> : null}
      </fieldset>
      <fieldset className="space-y-3" disabled={busy}>
        <legend className="mb-1 text-sm font-semibold">{copy.scopesTitle}</legend>
        {workspace.scopes.map((option) => (
          <label key={option.scope} className="flex items-start gap-2 text-sm">
            <Checkbox
              className="mt-1"
              checked={scopes.includes(option.scope)}
              disabled={!option.allowed || busy}
              onCheckedChange={(value) => setScopes((current) => toggle(current, option.scope, value === true))}
            />
            <span className="min-w-0">
              <span className={option.allowed ? undefined : 'text-muted-foreground'}>{labels[option.scope] ?? option.scope}</span>
              <span className="block font-mono text-xs text-muted-foreground">{option.scope}</span>
              {reason(option) ? <span className={option.allowed && option.high_impact ? 'block text-xs text-warning-subtle-foreground' : 'block text-xs text-muted-foreground'}>{reason(option)}</span> : null}
            </span>
          </label>
        ))}
        {needScope ? <p className="text-sm text-destructive">{copy.needScope}</p> : null}
      </fieldset>
      {risky ? (
        <p role="alert" className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2 text-sm text-destructive-subtle-foreground">
          <ShieldAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
          {copy.warning}
        </p>
      ) : null}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="outline" disabled={busy} onClick={() => onDecide({ approve: false })}>
          {copy.deny}
        </Button>
        <Button type="submit" disabled={busy || needBrand || needScope}>
          <Waiting pending={busy}>{copy.allow}</Waiting>
        </Button>
      </div>
    </form>
  )
}
