'use client'

import { Ban, Plug as PlugIcon } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { oauthApi, type OAuthGrant } from '@/lib/api/oauth'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'

import { SettingsCard } from './settings-card'

const GRANTS_KEY = ['oauth-grants']

/** Apps (MCP clients) the signed-in user has authorised, with revocation. */
export function ConnectedAppsCard() {
  const { dict, t } = useI18n()
  const copy = dict.connectedApps
  const queryClient = useQueryClient()
  const grants = useQuery({ queryKey: GRANTS_KEY, queryFn: oauthApi.grants })
  const [revoking, setRevoking] = useState<OAuthGrant | null>(null)
  const revoke = useMutation({
    mutationFn: (grantId: string) => oauthApi.revokeGrant(grantId),
    onSuccess: async () => {
      toast.success(copy.revoked)
      setRevoking(null)
      await queryClient.invalidateQueries({ queryKey: GRANTS_KEY })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <SettingsCard id="connected-apps" title={copy.title} description={copy.description}>
      {grants.isPending ? (
        <LoadingState rows={2} />
      ) : unreadable(grants) ? (
        <ErrorState error={grants.error} onRetry={() => void grants.refetch()} />
      ) : grants.data.length === 0 ? (
        <EmptyState icon={PlugIcon} title={copy.empty} />
      ) : (
        <ul className="divide-y divide-border">
          {grants.data.map((grant) => (
            <GrantRow key={grant.id} grant={grant} onRevoke={() => setRevoking(grant)} />
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => (open ? undefined : setRevoking(null))}
        title={t(copy.revokeTitle, { app: revoking?.client_name || copy.unnamed })}
        description={copy.revokeBody}
        confirmLabel={copy.revoke}
        pending={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate(revoking.id)}
      />
    </SettingsCard>
  )
}

function GrantRow({ grant, onRevoke }: { grant: OAuthGrant; onRevoke: () => void }) {
  const { dict } = useI18n()
  const { workspaces, workspaceId, brands } = useApp()
  const copy = dict.connectedApps
  const workspace = workspaces.find((entry) => entry.id === grant.workspace_id)
  const scopeLabels = dict.oauthConsent.scopes as Record<string, string>
  // Brand names are only known for the workspace currently open.
  const brandText =
    grant.brand_ids === null
      ? copy.allBrands
      : grant.workspace_id === workspaceId
        ? grant.brand_ids.map((id) => brands.find((brand) => brand.id === id)?.name ?? id.slice(0, 8)).join(', ')
        : String(grant.brand_ids.length)
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 py-3 text-sm first:pt-0 last:pb-0">
      <div className="min-w-0 space-y-1">
        <p dir="auto" className="font-medium break-words">{grant.client_name || copy.unnamed}</p>
        <p className="text-muted-foreground">
          {workspace?.name ?? grant.workspace_id.slice(0, 8)} · {copy.brands}: {brandText}
        </p>
        <p>{grant.scopes.map((scope) => scopeLabels[scope] ?? scope).join(' · ')}</p>
        <p className="flex flex-wrap gap-x-3 text-xs text-muted-foreground">
          <span>
            {copy.created} <Time value={grant.created_at} />
          </span>
          <span>
            {copy.lastUsed} <Time value={grant.last_used_at} />
          </span>
          <span>
            {copy.expires} <Time value={grant.expires_at} />
          </span>
        </p>
      </div>
      <Button type="button" variant="outline" size="sm" onClick={onRevoke} aria-label={`${copy.revoke}: ${grant.client_name || copy.unnamed}`}>
        <Ban aria-hidden />
        {copy.revoke}
      </Button>
    </li>
  )
}
