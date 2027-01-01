'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Loader2, Plug, Plus, Radio, Share2 as Share2Icon, ShieldCheck, Unplug } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { IconButton } from '@/components/common/icon-button'
import { codeText } from '@/lib/i18n/server-text'
import { Rich } from '@/lib/i18n/rich'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { GettingStarted } from '@/components/onboarding/getting-started'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { Kept } from '@/components/common/waiting'
import { PlatformIcon } from '@/components/common/platform-icon'
import { BrandDot, ProviderMark, ToneBadge } from '@/components/posts/status-badge'
import { AccountRulesDialog } from '@/components/schedule/account-rules-dialog'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { contentApi } from '@/lib/api/content-endpoints'
import { useCapabilities, useSocialAccounts } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import type { AccountStatus, SocialAccount } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { providerLabel } from '@/lib/composer/capabilities'
import type { Dictionary } from '@/lib/i18n'
import { groupAccounts } from '@/lib/pages/platform-apps'
import { reconnectOf } from '@/lib/pages/social'

import { CapabilityTable } from './capability-table'
import { ConnectPanel } from './connect-panel'
import { GoLiveDialog } from './go-live-dialog'
import { useConnectFlow } from './use-connect-flow'

export function SocialAccountsView() {
  const { can } = useApp()
  if (!can('social_accounts.read')) return <ForbiddenState permission="social_accounts.read" />
  return <SocialAccounts />
}

function SocialAccounts() {
  const { dict, t } = useI18n()
  const { workspaceId, selectedBrand, brands, brandsQuery, can } = useApp()
  const noBrand = brandsQuery.isSuccess && !brands.some((brand) => brand.status === 'active')
  const canManage = can('social_accounts.manage')
  const accounts = useSocialAccounts(workspaceId, selectedBrand?.id, true, { keep: true })
  const capabilities = useCapabilities(workspaceId)
  // New accounts go to the chosen brand; with "all brands" chosen, to the one picked beside the platforms.
  const [picked, setPicked] = useState('')
  const active = brands.filter((brand) => brand.status === 'active')
  const brandId = selectedBrand?.id ?? (active.some((brand) => brand.id === picked) ? picked : (active[0]?.id ?? ''))
  const groups = groupAccounts(accounts.data ?? [])
  const flow = useConnectFlow({ registered: capabilities.data?.registered_providers ?? [], brandId, accountCounts: new Map(groups.map((group) => [group.provider, group.accounts.length])) })

  return (
    <div className="space-y-8">
      <PageHeader title={dict.socialAccounts.title} description={dict.socialAccounts.subtitle} />
      <GettingStarted current="account" />
      {/* The capabilities too: they say what each account can do. */}
      {accounts.isPending || capabilities.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(accounts) ? (
        <ErrorState error={accounts.error} onRetry={() => void accounts.refetch()} />
      ) : accounts.data.length === 0 ? (
        <Kept busy={accounts.isPlaceholderData}>
          <EmptyState icon={Share2Icon} title={dict.socialAccounts.emptyTitle} description={dict.socialAccounts.emptyBody} />
        </Kept>
      ) : (
        <Kept busy={accounts.isPlaceholderData} className="space-y-2">
          {accounts.data.some((account) => account.provider === 'mock') ? <p className="text-sm text-muted-foreground">{dict.socialAccounts.testAccountNote}</p> : null}
          {groups.map((group) => (
            <section key={group.provider} aria-labelledby={`accounts-${group.provider}`} className="space-y-2 pt-2">
              <div className="flex flex-wrap items-center gap-2">
                <h2 id={`accounts-${group.provider}`} className="me-auto flex items-center gap-2 text-sm font-semibold">
                  <PlatformIcon provider={group.provider} />
                  {providerLabel(group.provider, dict)}
                  <span className="tabular font-normal text-muted-foreground">({group.accounts.length})</span>
                </h2>
                {canManage && group.provider !== 'mock' && flow.ready(group.provider) ? (
                  <Button type="button" size="sm" variant="ghost" disabled={!brandId || flow.pending} onClick={() => flow.start(group.provider)}>
                    <Plus aria-hidden />
                    {t(dict.platformApps.addAnother, { platform: providerLabel(group.provider, dict) })}
                  </Button>
                ) : null}
              </div>
              <ul className="divide-y divide-border rounded-lg border border-border bg-card">
                {group.accounts.map((account) => {
                  const reconnect = flow.ready(account.provider) ? reconnectOf(account, brands) : null
                  return <AccountRow key={account.id} account={account} canManage={canManage} connecting={flow.pending} onReconnect={reconnect ? () => flow.start(account.provider, reconnect) : undefined} />
                })}
              </ul>
            </section>
          ))}
        </Kept>
      )}
      {canManage && !noBrand ? (
        unreadable(capabilities) ? (
          <ErrorState error={capabilities.error} onRetry={() => void capabilities.refetch()} />
        ) : capabilities.data ? (
          <ConnectPanel capabilities={capabilities.data} flow={flow} brandId={brandId} onBrand={setPicked} />
        ) : (
          <LoadingState rows={2} />
        )
      ) : null}
      {flow.dialogs}
      {capabilities.data ? <CapabilityTable matrix={capabilities.data.matrix} /> : null}
    </div>
  )
}

const HEALTH_TONE: Record<AccountStatus, 'success' | 'warning' | 'danger' | 'muted'> = {
  active: 'success',
  needs_reconnect: 'warning',
  rate_limited: 'warning',
  disabled: 'muted',
  error: 'danger',
}

/** A code of Buffer's is said in words: it names what to do at Buffer, which the code alone does not. */
function accountErrorText(account: SocialAccount, dict: Dictionary): string {
  const code = account.last_error_code ?? ''
  return code.startsWith('buffer_') ? (codeText(dict.statusReasons, code, {}, dict) ?? code) : code
}

function AccountRow({ account, canManage, connecting, onReconnect }: { account: SocialAccount; canManage: boolean; connecting: boolean; onReconnect?: () => void }) {
  const { dict, t } = useI18n()
  const { workspaceId, brands, can } = useApp()
  const queryClient = useQueryClient()
  const brand = brands.find((entry) => entry.id === account.brand_id)
  const [dialog, setDialog] = useState<'live' | 'disconnect' | 'rules' | null>(null)
  const copy = dict.socialAccounts
  const refresh = () => queryClient.invalidateQueries({ queryKey: contentKeys.socialAccountsRoot(workspaceId) })
  const onError = (error: unknown) => toast.error(errorMessage(error, dict))
  const broken = account.status === 'needs_reconnect' || account.status === 'error'
  const reconnectButton =
    canManage && onReconnect ? (
      <Button type="button" size="xs" variant="outline" disabled={connecting} onClick={onReconnect}>
        <Plug aria-hidden />
        {dict.platformApps.reconnect}
      </Button>
    ) : null

  const validate = useMutation({
    mutationFn: () => contentApi.socialAccounts.validate(workspaceId, account.id),
    onSuccess: async (result) => {
      if (result.valid) toast.success(copy.valid)
      else toast.error(copy.invalid, { description: result.error ? (codeText(dict.problemKinds, result.error.kind, {}, dict) ?? result.error.message) : undefined })
      await refresh()
    },
    onError,
  })
  const setMode = useMutation({
    mutationFn: (mode: 'live' | 'validate_only') =>
      contentApi.socialAccounts.update(workspaceId, account.id, mode === 'live' ? { publish_mode: mode, confirm_live: true } : { publish_mode: mode }),
    onSuccess: async (_result, mode) => {
      toast.success(t(copy.modeChanged, { mode: copy.modes[mode] }))
      setDialog(null)
      await refresh()
    },
    onError,
  })
  const disconnect = useMutation({
    mutationFn: () => contentApi.socialAccounts.remove(workspaceId, account.id),
    onSuccess: async () => {
      toast.success(copy.disconnected)
      setDialog(null)
      await refresh()
    },
    onError,
  })

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-3 px-4 py-4 text-sm">
      <div className="min-w-0 flex-1 basis-64 space-y-1">
        <p className="flex items-center gap-2 font-medium">
          <ProviderMark provider={account.provider} />
          <span dir="auto" className="truncate">{account.display_name}</span>
        </p>
        <p className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
          {brand ? (
            <span className="flex items-center gap-1.5">
              <BrandDot color={brand.color} />
              <bdi>{brand.name}</bdi>
            </span>
          ) : null}
          <span>
            {copy.columns.validated}: <Time value={account.last_validated_at} />
          </span>
          {account.credential?.expires_at ? (
            <span>
              <Rich template={copy.tokenExpires} values={{ time: <Time value={account.credential.expires_at} /> }} />
            </span>
          ) : null}
          {account.rate_limited_until ? (
            <span>
              <Rich template={copy.rateLimitedUntil} values={{ time: <Time value={account.rate_limited_until} /> }} />
            </span>
          ) : null}
        </p>
        {account.last_error_code ? <p className="text-xs text-destructive">{t(copy.lastError, { code: accountErrorText(account, dict) })}</p> : null}
        {broken ? (
          <p className="flex flex-wrap items-center gap-2 text-xs text-warning-subtle-foreground">
            {copy.broken}
            {reconnectButton}
          </p>
        ) : null}
        {!account.daily_check ? <p className="text-xs text-muted-foreground">{copy.noDailyCheck}</p> : null}
        {account.app?.retired ? (
          <p className="flex flex-wrap items-center gap-2 text-xs text-warning-subtle-foreground">
            {dict.platformApps.retired}
            {broken ? null : reconnectButton}
          </p>
        ) : null}
        {!account.provider_available ? <p className="text-xs text-warning-subtle-foreground">{copy.providerUnavailable}</p> : null}
      </div>
      <ToneBadge tone={HEALTH_TONE[account.status]} status={account.status}>{copy.statuses[account.status]}</ToneBadge>
      {account.provider === 'mock' ? (
        <ToneBadge tone="muted" status="test_account">{copy.testAccount}</ToneBadge>
      ) : (
        <ToneBadge tone={account.publish_mode === 'live' ? 'danger' : 'info'} status={account.publish_mode}>{copy.modes[account.publish_mode]}</ToneBadge>
      )}
      {canManage ? (
        <div className="flex flex-wrap gap-2">
          <IconButton label={copy.validate} pendingLabel={copy.validating} icon={ShieldCheck} pendingIcon={Loader2} pending={validate.isPending} onClick={() => validate.mutate()} />
          {account.provider === 'mock' ? null : account.publish_mode === 'live' ? (
            <Button type="button" variant="outline" size="sm" disabled={setMode.isPending} onClick={() => setMode.mutate('validate_only')}>
              <ShieldCheck aria-hidden />
              {copy.goValidate}
            </Button>
          ) : (
            <Button type="button" variant="outline" size="sm" onClick={() => setDialog('live')}>
              <Radio aria-hidden />
              {copy.goLive}
            </Button>
          )}
          {can('brands.manage') ? <IconButton label={dict.postingSchedule.accountAction} icon={CalendarClock} onClick={() => setDialog('rules')} /> : null}
          <IconButton label={copy.disconnect} icon={Unplug} destructive onClick={() => setDialog('disconnect')} />
        </div>
      ) : null}
      <AccountRulesDialog open={dialog === 'rules'} onOpenChange={(open) => setDialog(open ? 'rules' : null)} workspaceId={workspaceId} brandId={account.brand_id} accountId={account.id} accountName={account.display_name} />
      <GoLiveDialog name={account.display_name} open={dialog === 'live'} onOpenChange={(open) => setDialog(open ? 'live' : null)} pending={setMode.isPending} onConfirm={() => setMode.mutate('live')} />
      <ConfirmDialog
        open={dialog === 'disconnect'}
        onOpenChange={(open) => setDialog(open ? 'disconnect' : null)}
        title={t(copy.disconnectTitle, { name: account.display_name })}
        description={copy.disconnectBody}
        confirmLabel={copy.disconnect}
        pending={disconnect.isPending}
        onConfirm={() => disconnect.mutate()}
      />
    </li>
  )
}
