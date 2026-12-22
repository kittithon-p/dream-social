'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import Link from 'next/link'
import { useParams, useRouter, useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { Rich } from '@/lib/i18n/rich'
import { PageHeader } from '@/components/common/page-header'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { contentApi } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import type { ConnectCallback } from '@/lib/api/content-schemas'
import { providerLabel } from '@/lib/composer/capabilities'
import { errorMessage } from '@/lib/errors'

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
  const platform = providerLabel(provider)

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

  const back = (
    <Link href="/social-accounts" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
      {copy.backToAccounts}
    </Link>
  )

  return (
    <div className="space-y-6">
      <PageHeader title={t(copy.title, { platform })} actions={back} />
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

function Candidates({ result }: { result: ConnectCallback }) {
  const { dict, t } = useI18n()
  const router = useRouter()
  const queryClient = useQueryClient()
  const copy = dict.oauthCallback
  const [selected, setSelected] = useState<string[]>([])
  const finish = useMutation({
    mutationFn: () =>
      contentApi.socialAccounts.connectFinish(result.workspace_id, result.provider, { connection_token: result.connection_token, external_account_ids: selected }),
    onSuccess: async (accounts) => {
      toast.success(t(copy.done, { count: accounts.length }))
      await queryClient.invalidateQueries({ queryKey: contentKeys.socialAccountsRoot(result.workspace_id) })
      router.replace('/social-accounts')
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  if (result.candidates.length === 0) return <p className="text-sm text-muted-foreground">{copy.noCandidates}</p>
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (selected.length > 0) finish.mutate()
      }}
    >
      <fieldset className="space-y-2">
        <legend className="font-semibold">{copy.pickTitle}</legend>
        <p className="text-sm text-muted-foreground">{copy.pickBody}</p>
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {result.candidates.map((candidate) => (
            <li key={candidate.external_account_id}>
              <label className="flex cursor-pointer items-center gap-3 px-4 py-3 text-sm">
                <Checkbox
                  checked={selected.includes(candidate.external_account_id)}
                  onCheckedChange={(value) =>
                    setSelected((current) => (value === true ? [...current, candidate.external_account_id] : current.filter((id) => id !== candidate.external_account_id)))
                  }
                />
                <span className="min-w-0 flex-1">
                  <span dir="auto" className="block truncate font-medium">{candidate.display_name || candidate.external_account_id}</span>
                  <span className="block text-xs text-muted-foreground">{[candidate.username, candidate.account_type].filter(Boolean).join(' · ')}</span>
                </span>
                {candidate.already_connected ? <span className="text-xs text-muted-foreground">{copy.alreadyConnected}</span> : null}
              </label>
            </li>
          ))}
        </ul>
      </fieldset>
      {result.expires_at ? (
        <p className="text-xs text-muted-foreground">
          <Rich template={copy.expires} values={{ time: <Time value={result.expires_at} /> }} />
        </p>
      ) : null}
      <Button type="submit" disabled={selected.length === 0 || finish.isPending}>
        {finish.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {finish.isPending ? copy.finishing : t(copy.finish, { count: selected.length })}
      </Button>
    </form>
  )
}
