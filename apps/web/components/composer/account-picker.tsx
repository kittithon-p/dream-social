'use client'

import { Info, TriangleAlert } from 'lucide-react'
import Link from 'next/link'
import { useId } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Checkbox } from '@/components/ui/checkbox'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import type { CapabilityMatrix, SocialAccount } from '@/lib/api/content-schemas'
import { accountGate, groupByProvider, providerLabel, sameAccountTwice, type Gate } from '@/lib/composer/capabilities'
import { cn } from '@/lib/utils'
import { atHandle } from '@/lib/pages/social'

import { ProviderMark } from '../posts/status-badge'

/** Destination accounts grouped by platform; options that cannot carry the content are disabled with the Thai reason. */
export function AccountPicker({
  accounts,
  matrix,
  selected,
  onChange,
  kind,
  mediaKinds,
  hasFirstComment,
  disabled = false,
  labelledBy,
  errorId,
}: {
  accounts: SocialAccount[]
  matrix: CapabilityMatrix | null
  selected: string[]
  onChange: (ids: string[]) => void
  kind: string
  mediaKinds: string[]
  hasFirstComment: (account: SocialAccount) => boolean
  disabled?: boolean
  /** The section heading names the group. */
  labelledBy: string
  /** Set while the section shows an error about the choice of accounts. */
  errorId?: string
}) {
  const { dict, t } = useI18n()
  if (accounts.length === 0) {
    return (
      <div className="rounded-md border border-dashed border-border px-4 py-5 text-sm">
        <p className="text-muted-foreground">{dict.composer.noAccounts}</p>
        <Link href="/social-accounts" className="mt-1 inline-block font-medium text-primary underline-offset-4 hover:underline">
          {dict.composer.noAccountsAction}
        </Link>
      </div>
    )
  }
  const toggle = (id: string, checked: boolean) => onChange(checked ? [...selected, id] : selected.filter((item) => item !== id))
  // A warning only: posting twice to one account can be meant.
  const twice = sameAccountTwice(accounts, selected)
  return (
    <fieldset aria-labelledby={labelledBy} aria-describedby={errorId} className="space-y-3" disabled={disabled}>
      <p className="tabular text-xs text-muted-foreground" role="status">
        {t(dict.composer.accountsSelected, { count: selected.length })}
      </p>
      {twice.length > 0 ? (
        <p role="alert" className="flex items-start gap-1.5 text-xs text-warning-subtle-foreground">
          <TriangleAlert className="size-4 shrink-0" aria-hidden />
          {t(dict.composer.sameAccountTwice, { accounts: twice.join(', ') })}
        </p>
      ) : null}
      {accounts.some((account) => account.provider === 'mock') ? <p className="text-xs text-muted-foreground">{dict.socialAccounts.testAccountNote}</p> : null}
      {groupByProvider(accounts).map((group) => (
        <div key={group.provider} role="group" aria-label={providerLabel(group.provider, dict)} className="space-y-1">
          <p className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
            <ProviderMark provider={group.provider} showLabel />
          </p>
          <ul className="grid grid-cols-1 gap-1 sm:grid-cols-2">
            {group.accounts.map((account) => {
              const gate = accountGate(account, { matrix, kind, mediaKinds, hasFirstComment: hasFirstComment(account), dict })
              const checked = selected.includes(account.id)
              return (
                <AccountOption
                  key={account.id}
                  account={account}
                  gate={gate}
                  checked={checked}
                  onCheckedChange={(value) => toggle(account.id, value)}
                />
              )
            })}
          </ul>
        </div>
      ))}
    </fieldset>
  )
}

function AccountOption({ account, gate, checked, onCheckedChange }: { account: SocialAccount; gate: Gate; checked: boolean; onCheckedChange: (checked: boolean) => void }) {
  const { dict } = useI18n()
  const id = useId()
  const blocked = gate.level === 'blocked'
  const reasonId = gate.reason ? `${id}-reason` : undefined
  return (
    <li
      className={cn(
        'flex min-w-0 items-start gap-2.5 rounded-md border px-3 py-2 text-sm',
        checked ? 'border-primary/60 bg-accent/60' : 'border-border',
        blocked && !checked && 'opacity-70',
        blocked && checked && 'border-destructive/50',
      )}
    >
      <Checkbox
        id={id}
        checked={checked}
        disabled={blocked && !checked}
        onCheckedChange={(value) => onCheckedChange(value === true)}
        aria-describedby={reasonId}
        className="mt-0.5"
      />
      <div className="min-w-0 flex-1">
        <label htmlFor={id} className="flex min-w-0 flex-wrap items-center gap-x-1.5 font-medium">
          <span dir="auto" className="max-w-full truncate">{account.display_name}</span>
          {account.provider === 'mock' ? (
            <span className="shrink-0 rounded border border-border px-1 text-[0.65rem] text-muted-foreground">{dict.socialAccounts.testAccount}</span>
          ) : account.publish_mode === 'live' ? (
            <span className="shrink-0 rounded border border-destructive/40 px-1 text-[0.65rem] text-destructive">{dict.composer.liveBadge}</span>
          ) : (
            <span className="shrink-0 rounded border border-border px-1 text-[0.65rem] text-muted-foreground">{dict.composer.validateOnlyBadge}</span>
          )}
        </label>
        {account.username ? <p className="truncate text-xs text-muted-foreground">{atHandle(account.username)}</p> : null}
        {gate.reason ? (
          <p id={reasonId} className={cn('mt-0.5 flex items-start gap-1 text-xs', blocked ? 'text-destructive' : 'text-warning-subtle-foreground')}>
            <span className="sr-only">{blocked ? dict.composer.accountBlocked : dict.composer.accountWarning}: </span>
            <span className="line-clamp-2">{gate.reason}</span>
          </p>
        ) : null}
      </div>
      {gate.reason ? (
        <Tooltip>
          <TooltipTrigger asChild>
            <button type="button" className="rounded p-0.5 text-muted-foreground hover:text-foreground" aria-label={`${dict.composer.accountReason}: ${gate.reason}`}>
              {blocked ? <TriangleAlert className="size-4" aria-hidden /> : <Info className="size-4" aria-hidden />}
            </button>
          </TooltipTrigger>
          <TooltipContent side="top" className="max-w-xs">
            {gate.reason}
          </TooltipContent>
        </Tooltip>
      ) : null}
    </li>
  )
}
