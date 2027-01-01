'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CircleAlert, Radio } from 'lucide-react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { contentApi } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import type { SocialAccount } from '@/lib/api/content-schemas'
import { errorMessage } from '@/lib/errors'

import { GoLiveDialog } from './go-live-dialog'

/**
 * After an account took the place of an earlier one it is back on "validate only", so posts already scheduled for it
 * would fail. Said here, with the switch, before the person leaves.
 */
export function ReplacedAccounts({ workspaceId, accounts }: { workspaceId: string; accounts: SocialAccount[] }) {
  const { dict } = useI18n()
  const { workspaceId: current, setWorkspace } = useApp()
  const router = useRouter()
  return (
    <div className="space-y-4">
      <div role="alert" className="flex items-start gap-2 rounded-md border border-warning/40 bg-warning-subtle px-3 py-3 text-sm text-warning-subtle-foreground">
        <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
        <p>{dict.oauthCallback.replacedNotice}</p>
      </div>
      <ul className="divide-y divide-border rounded-lg border border-border bg-card">
        {accounts.map((account) => (
          <Row key={account.id} workspaceId={workspaceId} account={account} />
        ))}
      </ul>
      <Link
        href="/social-accounts"
        onClick={(event) => {
          // Another workspace is chosen first, or its accounts page would open over the one still on screen.
          if (workspaceId === current || event.metaKey || event.ctrlKey || event.shiftKey) return setWorkspace(workspaceId)
          event.preventDefault()
          setWorkspace(workspaceId, () => router.push('/social-accounts'))
        }}
        className={buttonVariants({ size: 'sm' })}
      >
        {dict.oauthCallback.backToAccounts}
      </Link>
    </div>
  )
}

function Row({ workspaceId, account }: { workspaceId: string; account: SocialAccount }) {
  const { dict, t } = useI18n()
  const copy = dict.socialAccounts
  const queryClient = useQueryClient()
  const [asking, setAsking] = useState(false)
  const [live, setLive] = useState(false)
  const goLive = useMutation({
    mutationFn: () => contentApi.socialAccounts.update(workspaceId, account.id, { publish_mode: 'live', confirm_live: true }),
    onSuccess: async () => {
      setAsking(false)
      setLive(true)
      toast.success(t(copy.modeChanged, { mode: copy.modes.live }))
      await queryClient.invalidateQueries({ queryKey: contentKeys.socialAccountsRoot(workspaceId) })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
      <span dir="auto" className="min-w-0 flex-1 truncate font-medium">
        {account.display_name}
      </span>
      {live ? (
        <span className="text-xs text-muted-foreground">{copy.modes.live}</span>
      ) : (
        <Button type="button" variant="outline" size="sm" onClick={() => setAsking(true)}>
          <Radio aria-hidden />
          {copy.goLive}
        </Button>
      )}
      <GoLiveDialog name={account.display_name} open={asking} onOpenChange={setAsking} pending={goLive.isPending} onConfirm={() => goLive.mutate()} />
    </li>
  )
}
