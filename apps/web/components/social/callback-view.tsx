'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import Link from 'next/link'
import { useParams, useRouter, useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { Rich } from '@/lib/i18n/rich'
import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { contentApi } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import type { ConnectCallback, SocialAccount } from '@/lib/api/content-schemas'
import { providerLabel } from '@/lib/composer/capabilities'
import { useBrands } from '@/lib/api/hooks'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { backOnValidateOnly, brandToShow, finishEntry, MAX_CONNECT, unavailableText, type SameAnswer } from '@/lib/pages/social'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'

import { ReplacedAccounts } from './replaced-accounts'

/** Landing page of the platform redirect: exchanges code+state through the API, then lets the user pick accounts. */
export function CallbackView() {
  const { dict, t } = useI18n()
  const { provider } = useParams<{ provider: string }>()
  const search = useSearchParams()
  const code = search.get('code') ?? undefined
  const state = search.get('state') ?? undefined
  const platformError = search.get('error') ?? undefined
  const complete = Boolean(state) && Boolean(code || platformError)
  const copy = dict.oauthCallback
  const platform = providerLabel(provider, dict)
  const { workspaceId, workspaces } = useApp()

  // The state is single use: never retry or refetch this request.
  const exchange = useQuery({
    queryKey: ['oauth-callback', provider, state],
    queryFn: () => contentApi.socialAccounts.callback(provider, { code, state, error: platformError }),
    enabled: complete,
    retry: false,
    staleTime: Number.POSITIVE_INFINITY,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })

  // Another tab may have moved on to another workspace meanwhile. The connection still belongs to the one it was begun in, so that one is named.
  const home = exchange.data?.workspace_id
  const elsewhere = home === workspaceId ? undefined : workspaces.find((workspace) => workspace.id === home)?.name

  const back = (
    <Link href="/social-accounts" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
      {copy.backToAccounts}
    </Link>
  )

  return (
    <div className="space-y-6">
      <PageHeader title={t(copy.title, { platform })} description={elsewhere ? `${dict.shell.workspace}: ${elsewhere}` : undefined} actions={back} />
      {!complete ? (
        <p role="alert" className="text-sm text-destructive">
          {copy.missingParams}
        </p>
      ) : exchange.isPending ? (
        <LoadingState label={t(copy.exchanging, { platform })} rows={3} />
      ) : exchange.isError ? (
        <div className="space-y-2">
          <h2 className="font-semibold">{copy.failedTitle}</h2>
          <ErrorState error={exchange.error} />
        </div>
      ) : (
        <Candidates result={exchange.data} />
      )}
    </div>
  )
}

/** The channels a sign-in or a typed key offers. `onDone` is for a dialog, which closes where the landing page moves on. */
export function Candidates({ result, onDone }: { result: ConnectCallback; onDone?: () => void }) {
  const { dict, t } = useI18n()
  const router = useRouter()
  const queryClient = useQueryClient()
  const copy = dict.oauthCallback
  const { setBrand, setWorkspace } = useApp()
  const brandsQuery = useBrands(result.workspace_id)
  const brands = brandsQuery.data ?? []
  const active = brands.filter((brand) => brand.status === 'active')
  const [selected, setSelected] = useState<string[]>([])
  // Each page goes to a brand of its own; it starts as the brand the connection was begun for. A connected one stays where it is.
  const [chosenBrand, setChosenBrand] = useState<Record<string, string>>({})
  const [answers, setAnswers] = useState<Record<string, SameAnswer>>({})
  const [replaced, setReplaced] = useState<SocialAccount[]>([])
  type Candidate = ConnectCallback['candidates'][number]
  const connectedTo = (candidate: Candidate) => brands.find((brand) => brand.id === candidate.connected_brand_id)
  // A connected one stays with its brand. The server refuses it when this person may not see that brand, or when it is archived.
  const refusedFor = (candidate: Candidate) => {
    const unavailable = unavailableText(candidate, dict)
    if (unavailable) return unavailable
    if (!candidate.already_connected) return null
    const brand = connectedTo(candidate)
    if (!brand) return dict.errors.codes.account_in_other_brand
    return brand.status === 'active' ? null : inactive(brand.name)
  }
  const inactive = (brand: string) => `${t(copy.alreadyConnectedTo, { brand })} · ${dict.statusReasons.brand_inactive}`
  // The account it may be the same as: it stays with its own brand, and only while that brand takes connections.
  const matchOf = (candidate: Candidate) => {
    if (!candidate.possibly_same_as) return null
    const { brand_id: id } = candidate.possibly_same_as
    const brand = brands.find((entry) => entry.id === id)
    if (!brand) return { brand: null, refused: dict.errors.codes.account_in_other_brand }
    return { brand, refused: brand.status === 'active' ? null : inactive(brand.name) }
  }
  const brandOf = (candidate: Candidate): string | null => {
    if (candidate.already_connected) return candidate.connected_brand_id ?? result.brand_id
    const match = answers[candidate.external_account_id] === 'same' ? matchOf(candidate) : null
    if (match) return match.refused === null ? (match.brand?.id ?? null) : null
    const id = chosenBrand[candidate.external_account_id] ?? result.brand_id
    // Archived since then, or closed to this person: another one has to be chosen.
    return active.some((brand) => brand.id === id) ? id : null
  }
  // Brands change while this page is open: one refused by now is not sent, or the server would refuse the others with it.
  const chosen = result.candidates.filter((candidate) => selected.includes(candidate.external_account_id) && refusedFor(candidate) === null)
  const full = chosen.length >= MAX_CONNECT
  const entries = chosen.map((candidate) => finishEntry(candidate, brandOf(candidate), answers[candidate.external_account_id]))
  // One refused for a moment can come back on top of a full choice, so the number is checked here too.
  const sendable = chosen.length > 0 && chosen.length <= MAX_CONNECT && entries.every((entry) => entry !== null)
  const finish = useMutation({
    mutationFn: () =>
      contentApi.socialAccounts.connectFinish(result.workspace_id, result.provider, {
        connection_token: result.connection_token,
        accounts: entries.filter((entry) => entry !== null),
      }),
    onSuccess: async (accounts) => {
      toast.success(t(copy.done, { count: accounts.length }))
      await queryClient.invalidateQueries({ queryKey: contentKeys.socialAccountsRoot(result.workspace_id) })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  // Only for someone still on this page: whoever has gone elsewhere meanwhile is left where they are.
  const showResult = (accounts: SocialAccount[]) => {
    const silent = backOnValidateOnly(accounts, entries)
    if (silent.length > 0) return setReplaced(silent)
    setWorkspace(result.workspace_id, () => {
      const show = brandToShow(useWorkspaceStore.getState().brandId, accounts.map((account) => account.brand_id))
      if (show) setBrand(show)
      if (onDone) onDone()
      else router.replace('/social-accounts')
    })
  }

  if (brandsQuery.isPending) return <LoadingState rows={3} />
  if (unreadable(brandsQuery)) return <ErrorState error={brandsQuery.error} onRetry={() => void brandsQuery.refetch()} />
  if (replaced.length > 0) return <ReplacedAccounts workspaceId={result.workspace_id} accounts={replaced} />
  if (result.candidates.length === 0) return <p className="text-sm text-muted-foreground">{copy.noCandidates}</p>
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (sendable) finish.mutate(undefined, { onSuccess: showResult })
      }}
    >
      <fieldset className="space-y-2">
        <legend className="font-semibold">{copy.pickTitle}</legend>
        <p className="text-sm text-muted-foreground">{copy.pickBody}</p>
        {result.candidates.length > MAX_CONNECT ? <p className="text-sm text-muted-foreground">{t(copy.limit, { count: MAX_CONNECT })}</p> : null}
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {result.candidates.map((candidate) => {
            const name = candidate.display_name || candidate.external_account_id
            const picked = chosen.includes(candidate)
            const refused = refusedFor(candidate)
            const home = connectedTo(candidate)
            const brandId = brandOf(candidate)
            const match = matchOf(candidate)
            const same = answers[candidate.external_account_id] === 'same'
            return (
              <li key={candidate.external_account_id} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3 text-sm">
                <label className="flex min-w-0 flex-1 basis-52 cursor-pointer items-center gap-3">
                  <Checkbox
                    checked={picked}
                    disabled={refused !== null || (full && !picked)}
                    onCheckedChange={(value) =>
                      setSelected((current) => (value === true ? [...current, candidate.external_account_id] : current.filter((id) => id !== candidate.external_account_id)))
                    }
                  />
                  <span className="min-w-0 flex-1">
                    <span dir="auto" className="block truncate font-medium">{name}</span>
                    <span className="block text-xs text-muted-foreground">{[candidate.username, candidate.account_type].filter(Boolean).join(' · ')}</span>
                    {refused || candidate.already_connected ? (
                      <span className="block text-xs text-warning-subtle-foreground">{refused ?? (home ? t(copy.alreadyConnectedTo, { brand: home.name }) : copy.alreadyConnected)}</span>
                    ) : null}
                  </span>
                </label>
                {picked && same && match?.brand && match.refused === null ? <span className="text-xs text-muted-foreground">{t(copy.alreadyConnectedTo, { brand: match.brand.name })}</span> : null}
                {picked && (active.length > 1 || brandId === null) && !candidate.already_connected && !same ? (
                  <NativeSelect size="sm" aria-label={t(copy.brandOf, { account: name })} value={brandId ?? ''} onChange={(event) => setChosenBrand((current) => ({ ...current, [candidate.external_account_id]: event.target.value }))}>
                    {brandId === null ? <NativeSelectOption value="">{dict.mediaPage.chooseBrand}</NativeSelectOption> : null}
                    {active.map((brand) => (
                      <NativeSelectOption key={brand.id} value={brand.id}>
                        {brand.name}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                ) : null}
                {picked && candidate.possibly_same_as ? (
                  <fieldset className="w-full space-y-1 rounded-md border border-warning/40 px-3 py-2">
                    <legend className="px-1 text-sm font-medium">{t(copy.sameQuestion, { account: candidate.possibly_same_as.display_name })}</legend>
                    {(['same', 'separate'] as const).map((value) => (
                      <label key={value} className="flex items-start gap-2">
                        <input
                          type="radio"
                          name={`same-${candidate.external_account_id}`}
                          className="mt-1 size-4 accent-[var(--primary)]"
                          checked={answers[candidate.external_account_id] === value}
                          disabled={value === 'same' && match?.refused !== null}
                          onChange={() => setAnswers((current) => ({ ...current, [candidate.external_account_id]: value }))}
                        />
                        {copy.sameAnswers[value]}
                      </label>
                    ))}
                    {match?.refused ? <p className="text-xs text-warning-subtle-foreground">{match.refused}</p> : null}
                  </fieldset>
                ) : null}
              </li>
            )
          })}
        </ul>
      </fieldset>
      {result.expires_at ? (
        <p className="text-xs text-muted-foreground">
          <Rich template={copy.expires} values={{ time: <Time value={result.expires_at} /> }} />
        </p>
      ) : null}
      <Button type="submit" disabled={!sendable || finish.isPending}>
        {finish.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {finish.isPending ? copy.finishing : t(copy.finish, { count: chosen.length })}
      </Button>
    </form>
  )
}
