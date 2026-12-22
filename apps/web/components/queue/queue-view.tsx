'use client'

import { useMutation } from '@tanstack/react-query'
import { OctagonX, Pause, Play } from 'lucide-react'
import Link from 'next/link'
import { useMemo, useState } from 'react'
import { toast } from 'sonner'

import { statusReasonText } from '@/lib/i18n/server-text'
import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { PostDetailSheet } from '@/components/posts/post-detail-sheet'
import { ProviderMark, StatusBadge } from '@/components/posts/status-badge'
import { useInvalidateContent } from '@/components/posts/use-content-invalidate'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { contentApi, type PauseInput } from '@/lib/api/content-endpoints'
import { useQueue, useSocialAccounts } from '@/lib/api/content-hooks'
import type { QueueItem, QueuePause, SocialAccount } from '@/lib/api/content-schemas'
import { errorMessage } from '@/lib/errors'

import { EmergencyDialog, PauseDialog } from './queue-dialogs'
import { groupByAccount } from '@/lib/pages/queue'

export function QueueView() {
  const { can } = useApp()
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  return <QueueBoard />
}

function QueueBoard() {
  const { dict, t } = useI18n()
  const { workspaceId, selectedBrand, access, can } = useApp()
  const invalidate = useInvalidateContent()
  const queue = useQueue(workspaceId, selectedBrand?.id)
  const accounts = useSocialAccounts(workspaceId, undefined, can('social_accounts.read'))
  const [openPost, setOpenPost] = useState<string | null>(null)
  const [dialog, setDialog] = useState<'pause' | 'emergency' | null>(null)

  const canControl = can('queue.control')
  const allBrands = access?.all_brands === true
  const pauses = queue.data?.pauses ?? []
  const emergency = pauses.some((pause) => pause.is_emergency)
  const groups = useMemo(() => groupByAccount(queue.data?.items ?? []), [queue.data])

  const pause = useMutation({
    mutationFn: (input: PauseInput) => contentApi.queue.pause(workspaceId, input),
    onSuccess: async (result) => {
      toast.success(t(dict.queuePage.stopped, { count: result.affected_targets }))
      setDialog(null)
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const resume = useMutation({
    mutationFn: (pauseId: string) => contentApi.queue.resume(workspaceId, pauseId),
    onSuccess: async (result) => {
      toast.success(t(dict.queuePage.resumed, { count: result.affected_targets }))
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  return (
    <div className="space-y-6">
      <PageHeader
        title={dict.queuePage.title}
        description={dict.queuePage.subtitle}
        actions={
          canControl ? (
            <>
              <Button type="button" variant="outline" onClick={() => setDialog('pause')}>
                <Pause aria-hidden />
                {dict.queuePage.pause}
              </Button>
              <Button type="button" variant="destructive" disabled={!allBrands || emergency} onClick={() => setDialog('emergency')}>
                <OctagonX aria-hidden />
                {dict.queuePage.emergencyStop}
              </Button>
            </>
          ) : undefined
        }
      />
      {canControl && !allBrands ? <p className="text-xs text-muted-foreground">{dict.queuePage.emergencyNeedsAllBrands}</p> : null}

      {emergency ? (
        <p role="alert" className="flex items-center gap-2 rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2.5 text-sm font-medium text-destructive-subtle-foreground">
          <OctagonX className="size-4 shrink-0" aria-hidden />
          {dict.queuePage.emergencyActive}
        </p>
      ) : null}

      {queue.isPending ? (
        <LoadingState rows={5} />
      ) : queue.isError ? (
        <ErrorState error={queue.error} onRetry={() => void queue.refetch()} />
      ) : (
        <>
          <PauseList pauses={pauses} accounts={accounts.data ?? []} canControl={canControl} allBrands={allBrands} pending={resume.isPending} onResume={(id) => resume.mutate(id)} />
          {groups.length === 0 ? (
            <EmptyState
              art="calendar"
              title={dict.queuePage.emptyTitle}
              description={dict.queuePage.emptyBody}
              action={
                can('posts.draft') ? (
                  <Link href="/posts/new" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                    {dict.nav.items.createPost}
                  </Link>
                ) : undefined
              }
            />
          ) : (
            <div className="space-y-6">
              <p className="text-sm text-muted-foreground">{t(dict.queuePage.upcoming, { count: queue.data.items.length })}</p>
              {groups.map((group) => (
                <AccountQueue key={group.accountId} items={group.items} onOpen={setOpenPost} />
              ))}
            </div>
          )}
        </>
      )}

      <PauseDialog open={dialog === 'pause'} onOpenChange={(open) => (open ? undefined : setDialog(null))} accounts={accounts.data ?? []} pending={pause.isPending} onSubmit={(input) => pause.mutate(input)} />
      <EmergencyDialog open={dialog === 'emergency'} onOpenChange={(open) => (open ? undefined : setDialog(null))} pending={pause.isPending} onConfirm={(reason) => pause.mutate({ emergency: true, reason })} />
      <PostDetailSheet postId={openPost} onOpenChange={(open) => (open ? undefined : setOpenPost(null))} />
    </div>
  )
}

function PauseList({
  pauses,
  accounts,
  canControl,
  allBrands,
  pending,
  onResume,
}: {
  pauses: QueuePause[]
  accounts: SocialAccount[]
  canControl: boolean
  allBrands: boolean
  pending: boolean
  onResume: (pauseId: string) => void
}) {
  const { dict, t, locale } = useI18n()
  const { brands } = useApp()
  if (pauses.length === 0) return <p className="text-sm text-muted-foreground">{dict.queuePage.noPauses}</p>
  const scope = dict.queuePage.pauseScope
  const kinds = dict.contentKinds as Record<string, string>
  const label = (pause: QueuePause) => {
    const parts: string[] = []
    if (pause.social_account_id) parts.push(t(scope.account, { name: accounts.find((account) => account.id === pause.social_account_id)?.display_name ?? pause.social_account_id.slice(0, 8) }))
    else if (pause.brand_id) parts.push(t(scope.brand, { name: brands.find((brand) => brand.id === pause.brand_id)?.name ?? pause.brand_id.slice(0, 8) }))
    else parts.push(scope.workspace)
    if (pause.content_kind) parts.push(t(scope.kind, { kind: kinds[pause.content_kind] ?? pause.content_kind }))
    return parts.join(' · ')
  }
  return (
    <section aria-labelledby="active-pauses" lang={locale} className="space-y-2">
      <h2 id="active-pauses" className="text-sm font-semibold">
        {dict.queuePage.activePauses}
      </h2>
      <ul className="divide-y divide-border rounded-lg border border-warning/40 bg-card">
        {pauses.map((pause) => (
          <li key={pause.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
            <div className="min-w-0 space-y-0.5 text-sm">
              <p className="font-medium">{label(pause)}</p>
              <p className="text-muted-foreground">{pause.paused_by_type === 'system' && pause.reason === 'account_health' ? dict.socialAccounts.healthPause : pause.reason}</p>
              <p className="text-xs text-muted-foreground">
                <Time value={pause.paused_at} />
              </p>
            </div>
            {canControl ? (
              <Button type="button" variant="outline" size="sm" disabled={pending || (pause.brand_id === null && pause.social_account_id === null && !allBrands)} onClick={() => onResume(pause.id)}>
                <Play aria-hidden />
                {dict.queuePage.resume}
              </Button>
            ) : null}
          </li>
        ))}
      </ul>
    </section>
  )
}

function AccountQueue({ items, onOpen }: { items: QueueItem[]; onOpen: (postId: string) => void }) {
  const { dict } = useI18n()
  const first = items[0]
  if (!first) return null
  const kinds = dict.contentKinds as Record<string, string>
  return (
    <section aria-label={first.account_name} className="space-y-2">
      <h2 className="flex items-center gap-2 text-sm font-semibold">
        <ProviderMark provider={first.provider} />
        {first.account_name}
        <span className="tabular font-normal text-muted-foreground">({items.length})</span>
      </h2>
      <ul className="divide-y divide-border rounded-lg border border-border bg-card">
        {items.map((item) => (
          <li key={item.target_id}>
            <button type="button" onClick={() => onOpen(item.post_id)} className="flex w-full flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 text-start text-sm hover:bg-muted/60">
              <span className="tabular w-40 shrink-0 text-muted-foreground">{item.scheduled_at ? <Time value={item.scheduled_at} /> : dict.queuePage.noTime}</span>
              <span dir="auto" className="min-w-0 flex-1 truncate font-medium">{item.title || dict.postList.untitled}</span>
              <span className="text-xs text-muted-foreground">{kinds[item.content_kind] ?? item.content_kind}</span>
              <StatusBadge status={item.status} />
              {statusReasonText(item, dict) ? <span className="w-full text-xs text-muted-foreground">{statusReasonText(item, dict)}</span> : null}
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}
