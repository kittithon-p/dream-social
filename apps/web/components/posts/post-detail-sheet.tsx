'use client'

import { useMutation, useQuery } from '@tanstack/react-query'
import { BadgeCheck, BookmarkPlus, CalendarClock, Copy, ExternalLink, EyeOff, Pencil, RotateCw, Send, Trash2, XCircle, Zap } from 'lucide-react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useMemo, useState } from 'react'
import { toast } from 'sonner'

import { codeText, statusReasonText } from '@/lib/i18n/server-text'
import { Rich } from '@/lib/i18n/rich'
import { SaveTemplateDialog } from '@/components/templates/template-dialogs'
import { useApp } from '@/components/app/app-context'
import { ReviewSheet } from '@/components/approvals/review-sheet'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { bulkApi } from '@/lib/api/bulk'
import { contentApi } from '@/lib/api/content-endpoints'
import { postPreviewQuery, usePost, usePostApprovals, whileBlocked } from '@/lib/api/content-hooks'
import type { ApprovalRequest, PostDetail, PostTarget } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { providerLabel } from '@/lib/composer/capabilities'
import { blockingIssues, contentIssues, isEngineUnavailable, isVersionConflict } from '@/lib/composer/errors'
import { errorMessage } from '@/lib/errors'
import { useLeft } from '@/lib/hooks/use-left'
import { openApprovalRequest, stillPublished } from '@/lib/pages/post-review'

import { OVERDUE_REASON, OverdueNotice } from './overdue-notice'
import { CANCELLABLE_STATUSES, canSchedule, isApprovedCurrent, needsResendConfirmation, EDITABLE_STATUSES, postLabel, releaseNotice, SUBMITTABLE_STATUSES } from './post-labels'
import { ResolveDialog } from './resolve-dialog'
import { ContentIssueList } from './rule-violations'
import { SeriesButtons } from '@/components/series/series-buttons'
import { ScheduleDialog } from './schedule-dialog'
import { BrandDot, ProviderMark, StatusBadge } from './status-badge'
import { useInvalidateContent } from './use-content-invalidate'
import { TermsFor, hasTerms } from '../composer/account-settings'
import { VersionText } from './version-text'

/** Slide-over with a post's current version, targets, approval history and every post action. */
export function PostDetailSheet({ postId, onOpenChange }: { postId: string | null; onOpenChange: (open: boolean) => void }) {
  const { dict } = useI18n()
  return (
    <Sheet open={postId !== null} onOpenChange={onOpenChange}>
      <SheetContent side="right" className="w-full gap-0 overflow-y-auto sm:max-w-xl">
        <SheetHeader className="border-b border-border">
          <SheetTitle>{dict.postDetail.title}</SheetTitle>
          <SheetDescription className="sr-only">{dict.postDetail.title}</SheetDescription>
        </SheetHeader>
        {postId ? <PostDetailBody postId={postId} onClose={() => onOpenChange(false)} /> : null}
      </SheetContent>
    </Sheet>
  )
}

function PostDetailBody({ postId, onClose }: { postId: string; onClose: () => void }) {
  const { workspaceId } = useApp()
  const detail = usePost(workspaceId, postId)
  if (detail.isPending) return <LoadingState className="p-4" rows={5} />
  if (unreadable(detail)) return <ErrorState className="m-4" error={detail.error} onRetry={() => void detail.refetch()} />
  return (
    <>
      <RefreshFailed className="mx-4 mt-4" query={detail} />
      <PostDetailContent detail={detail.data} onClose={onClose} />
    </>
  )
}

export function PostDetailContent({ detail, onClose, page = false }: { detail: PostDetail; onClose: () => void; page?: boolean }) {
  // On its own page the title follows the page's h1; in the side sheet it follows the sheet's h2.
  const Title = page ? 'h2' : 'h3'
  const Part = page ? 'h3' : 'h4'
  const { dict, t } = useI18n()
  const { workspaceId, brands, can } = useApp()
  const router = useRouter()
  const invalidate = useInvalidateContent()
  const left = useLeft()
  const { post, version } = detail
  const brand = brands.find((entry) => entry.id === post.brand_id)
  const [scheduleOpen, setScheduleOpen] = useState(false)
  // The version on the screen when a question was opened. The page may load a newer one behind it, which nobody has read.
  const [seen, setSeen] = useState(version.id)
  const [confirm, setConfirm] = useState<'cancel' | 'delete' | 'publish' | null>(null)
  const [resolving, setResolving] = useState<PostTarget | null>(null)
  const [resending, setResending] = useState<PostTarget | null>(null)
  const [deleting, setDeleting] = useState<PostTarget | null>(null)
  const [marking, setMarking] = useState<PostTarget | null>(null)
  const [actionError, setActionError] = useState<unknown>(null)
  const [savingTemplate, setSavingTemplate] = useState(false)
  const [reviewing, setReviewing] = useState<ApprovalRequest | null>(null)

  const accountNames = useMemo(() => {
    const map = new Map<string, string>()
    for (const target of version.targets) {
      map.set(target.id, target.account_name)
      map.set(target.social_account_id, target.account_name)
    }
    return map
  }, [version.targets])

  const onError = (error: unknown) => {
    setActionError(error)
    toast.error(errorMessage(error, dict))
  }

  const submit = useMutation({
    mutationFn: () => contentApi.approvals.submit(workspaceId, post.id, version),
    onSuccess: async (result) => {
      setActionError(null)
      toast.success(result.auto_approved ? dict.composer.autoApproved : dict.composer.submitted)
      await invalidate()
    },
    onError: (error) => {
      onError(error)
      if (isVersionConflict(error)) void invalidate()
    },
  })
  const cancel = useMutation({
    mutationFn: () => contentApi.posts.cancel(workspaceId, post.id),
    onSuccess: async (result) => {
      toast.success(t(dict.postDetail.cancelled, { count: result.cancelled_targets }))
      setConfirm(null)
      await invalidate()
    },
    onError,
  })
  const remove = useMutation({
    mutationFn: () => contentApi.posts.remove(workspaceId, post.id),
    onSuccess: async () => {
      toast.success(dict.postDetail.deleted)
      setConfirm(null)
      await invalidate()
      if (!left.current) onClose()
    },
    onError,
  })
  const duplicate = useMutation({
    mutationFn: () => contentApi.posts.duplicate(workspaceId, post.id),
    onSuccess: async (result) => {
      toast.success(dict.postDetail.duplicated)
      await invalidate()
      if (!left.current) router.push(`/posts/new?post=${result.post.id}`)
    },
    onError,
  })
  const publishNow = useMutation({
    mutationFn: () => contentApi.posts.publishNow(workspaceId, post.id, seen),
    onSuccess: async (result) => {
      setActionError(null)
      setConfirm(null)
      // Pressing "publish now" is not scheduling: say what happens, as the composer does.
      toast.success(dict.composer.publishQueued, { description: t(dict.dashboardWidgets.scheduledCount, { count: result.targets.length }) })
      await invalidate()
    },
    onError: (error) => {
      // Close the question so that the explanation under the buttons can be read.
      setConfirm(null)
      onError(error)
      // Somebody saved another text meanwhile: show it before it can be published.
      if (isVersionConflict(error)) void invalidate()
    },
  })
  const markRemoved = useMutation({
    mutationFn: (targetId: string) => bulkApi.markRemoved(workspaceId, post.id, targetId),
    onSuccess: async () => {
      toast.success(dict.deletePublished.marked)
      setMarking(null)
      await invalidate()
    },
    onError,
  })
  const deletePublished = useMutation({
    mutationFn: (targetId: string) => bulkApi.deletePublished(workspaceId, post.id, targetId),
    onSuccess: async (result) => {
      // A comment that is still on the platform, or may be, is not something to celebrate quietly.
      if (result.first_comment === 'stays' || result.first_comment === 'unknown') toast.warning(dict.deletePublished.done, { description: dict.deletePublished.left[result.first_comment], duration: 10_000 })
      else toast.success(dict.deletePublished.done)
      setDeleting(null)
      await invalidate()
    },
    onError: (error) => {
      setDeleting(null)
      onError(error)
    },
  })
  const retryFailed = useMutation({
    mutationFn: () => contentApi.posts.retryFailed(workspaceId, post.id),
    onSuccess: async (result) => {
      const checking = result.checking_targets > 0 ? t(dict.postDetail.checking, { count: result.checking_targets }) : undefined
      toast.success(t(dict.postDetail.retried, { count: result.retried_targets }), { description: checking, duration: checking ? 10_000 : undefined })
      await invalidate()
    },
    onError,
  })
  const retryTarget = useMutation({
    mutationFn: (targetId: string) => contentApi.posts.retryTarget(workspaceId, post.id, targetId),
    onSuccess: async () => {
      toast.success(dict.postDetail.retryTargetDone)
      await invalidate()
    },
    onError,
  })

  const askPublish = () => {
    setSeen(version.id)
    setConfirm('publish')
  }
  const askSchedule = () => {
    setSeen(version.id)
    setScheduleOpen(true)
  }

  const canDraft = can('posts.draft')
  const canPublish = can('posts.publish')
  const sendable = canSchedule(post, canPublish)
  const canScheduleNow = can('posts.schedule') && sendable
  const preview = useQuery({ ...postPreviewQuery(workspaceId, post.id, version.id), refetchInterval: sendable ? whileBlocked : false })
  const refused = sendable ? blockingIssues(preview.data) : []
  // The server takes nothing new for an archived brand.
  const closed = brand !== undefined && brand.status !== 'active'
  // Whoever releases a post without an approval has read what each account gets, so that text has to be on the screen.
  const unread = !isApprovedCurrent(post) && preview.data === undefined
  const locked = closed || (sendable && (unread || preview.data?.blocking === true))
  const overdue = version.targets.find((target) => target.status_reason_code === OVERDUE_REASON)
  const isScheduled = CANCELLABLE_STATUSES.has(post.status)
  const notice = releaseNotice(post, dict.composer)
  const hasRetryable = version.targets.some((target) => target.status === 'FAILED' || target.status === 'UNKNOWN')
  const toReview = can('posts.approve') ? openApprovalRequest(detail) : null
  const published = stillPublished(version.targets, canPublish && can('posts.delete'))
  const platforms = (providers: string[]) => providers.map((p) => providerLabel(p, dict)).join(', ')
  const deleteBody = [
    dict.postDetail.deleteConfirmBody,
    published.deletable.length + published.manual.length > 0 ? dict.postDetail.deleteKeepsPublished : '',
    published.deletable.length > 0
      ? t(dict.postDetail.deleteRemoveFirst, { actions: published.deletable.map((provider) => `“${t(dict.deletePublished.action, { platform: providerLabel(provider, dict) })}”`).join(', ') })
      : '',
    published.manual.length > 0 ? t(dict.postDetail.deleteByHand, { platforms: platforms(published.manual) }) : '',
  ].filter(Boolean).join(' ')
  const firstScheduled = version.targets.map((target) => target.scheduled_at).find(Boolean) ?? null
  const busy = submit.isPending || cancel.isPending || remove.isPending || duplicate.isPending || retryFailed.isPending || publishNow.isPending

  return (
    <div className="space-y-6 p-4">
      <section className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge status={post.status} />
          {brand ? (
            <span className="inline-flex items-center gap-1.5 text-sm text-muted-foreground">
              <BrandDot color={brand.color} />
              <bdi>{brand.name}</bdi>
            </span>
          ) : null}
          <span className="text-xs text-muted-foreground">{t(dict.postDetail.version, { version: version.version_no })}</span>
        </div>
        <Title className="text-lg font-semibold">{postLabel({ title: post.title, caption: version.caption }, dict.postDetail.untitled)}</Title>
        {statusReasonText(post, dict) ? <p className="text-sm text-muted-foreground">{statusReasonText(post, dict)}</p> : null}
      </section>

      <div className="flex flex-wrap gap-2">
        {toReview ? (
          <Button type="button" size="sm" onClick={() => setReviewing(toReview)}>
            <BadgeCheck aria-hidden />
            {dict.approvalsPage.review}
          </Button>
        ) : null}
        {canDraft && EDITABLE_STATUSES.has(post.status) ? (
          <Link href={`/posts/new?post=${post.id}`} className={buttonVariants({ size: 'sm', variant: 'outline' })}>
            <Pencil aria-hidden />
            {dict.postDetail.actions.edit}
          </Link>
        ) : null}
        {canDraft ? (
          <Button type="button" size="sm" variant="outline" onClick={() => duplicate.mutate()} disabled={busy || closed}>
            <Copy aria-hidden />
            {dict.postDetail.actions.duplicate}
          </Button>
        ) : null}
        {can('campaigns.manage') && version.caption.trim() ? (
          <Button type="button" size="sm" variant="outline" onClick={() => setSavingTemplate(true)}>
            <BookmarkPlus aria-hidden />
            {dict.templates.save}
          </Button>
        ) : null}
        {canDraft && SUBMITTABLE_STATUSES.has(post.status) ? (
          <Button type="button" size="sm" variant={canPublish ? 'outline' : 'default'} onClick={() => submit.mutate()} disabled={busy || closed}>
            <Send aria-hidden />
            {dict.postDetail.actions.submit}
          </Button>
        ) : null}
        <SeriesButtons postId={post.id} versionId={version.id} canCreate={can('posts.schedule')} locked={closed || (canPublish && preview.data === undefined)} />
        {canScheduleNow && !overdue ? (
          <Button type="button" size="sm" onClick={askSchedule} disabled={busy || locked}>
            <CalendarClock aria-hidden />
            {isScheduled ? dict.postDetail.actions.reschedule : dict.postDetail.actions.schedule}
          </Button>
        ) : null}
        {canPublish && sendable && !overdue ? (
          <Button type="button" size="sm" variant="destructive" onClick={askPublish} disabled={busy || locked}>
            <Zap aria-hidden />
            {dict.composer.actions.publishNow}
          </Button>
        ) : null}
        {can('posts.schedule') && isScheduled && !overdue ? (
          <Button type="button" size="sm" variant="outline" onClick={() => setConfirm('cancel')} disabled={busy}>
            <XCircle aria-hidden />
            {dict.postDetail.actions.cancel}
          </Button>
        ) : null}
        {canPublish && hasRetryable ? (
          <Button type="button" size="sm" variant="outline" onClick={() => retryFailed.mutate()} disabled={busy}>
            <RotateCw aria-hidden />
            {dict.postDetail.actions.retryFailed}
          </Button>
        ) : null}
        {can('posts.delete') ? (
          <Button type="button" size="sm" variant="ghost" className="text-destructive hover:text-destructive" onClick={() => setConfirm('delete')} disabled={busy}>
            <Trash2 aria-hidden />
            {dict.postDetail.actions.delete}
          </Button>
        ) : null}
      </div>
      {isEngineUnavailable(actionError) ? (
        <p role="alert" className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">
          {dict.errors.codes.engine_unavailable}
        </p>
      ) : null}
      {closed && (canDraft || can('posts.schedule')) ? <p className="text-sm text-warning-subtle-foreground">{dict.errors.codes.brand_inactive}</p> : null}
      <ContentIssueList issues={contentIssues(actionError).length > 0 ? contentIssues(actionError) : refused} accountNames={accountNames} />

      {overdue ? (
        <OverdueNotice
          text={codeText(dict.statusReasons, overdue.status_reason_code, overdue.status_reason_params, dict) ?? overdue.status_reason ?? dict.overdue.waiting}
          busy={busy}
          locked={locked}
          onPublish={askPublish}
          onReschedule={askSchedule}
          onCancel={() => setConfirm('cancel')}
        />
      ) : null}

      <section aria-labelledby="pd-targets" className="space-y-2">
        <Part id="pd-targets" className="text-sm font-medium">
          {dict.postDetail.targets}
        </Part>
        {version.targets.length === 0 ? (
          <p className="text-sm text-muted-foreground">{dict.postDetail.noTargets}</p>
        ) : (
          <ul className="divide-y divide-border rounded-md border border-border">
            {version.targets.map((target) => (
              <li key={target.id} className="space-y-1.5 px-3 py-2.5 text-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <ProviderMark provider={target.provider} />
                  <span dir="auto" className="min-w-0 flex-1 truncate font-medium">{target.account_name}</span>
                  <StatusBadge status={target.status} />
                </div>
                <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
                  <span>{(dict.formats as Record<string, string>)[target.content_format] ?? target.content_format}</span>
                  {target.scheduled_at ? <span><Rich template={dict.postDetail.scheduledFor} values={{ time: <Time value={target.scheduled_at} className="tabular" /> }} /></span> : null}
                  {target.published_at ? <span><Rich template={dict.postDetail.publishedAt} values={{ time: <Time value={target.published_at} className="tabular" /> }} /></span> : null}
                  {target.removed_at ? <span className="text-destructive"><Rich template={target.removed_by_hand ? dict.deletePublished.markedRemoved : dict.deletePublished.removed} values={{ time: <Time value={target.removed_at} className="tabular" /> }} /></span> : null}
                  {target.attempt_count > 0 ? <span>{t(dict.postDetail.attempts, { count: target.attempt_count })}</span> : null}
                </div>
                {target.status_reason_code || target.last_error_message || target.status_reason ? (
                  <p className="text-xs text-destructive">
                    {dict.postDetail.lastError}: {codeText(dict.statusReasons, target.status_reason_code, target.status_reason_params, dict) ?? target.last_error_message ?? target.status_reason}
                    {target.last_error_code ? <span className="font-mono"> ({target.last_error_code})</span> : null}
                  </p>
                ) : null}
                {needsResendConfirmation(target) ? (
                  <p className="text-xs font-medium text-warning-subtle-foreground">{dict.postDetail.resendNeedsConfirmation}</p>
                ) : target.status === 'UNKNOWN' ? (
                  <p className="text-xs text-warning-subtle-foreground">{dict.postDetail.unknownNote}</p>
                ) : null}
                <div className="flex flex-wrap gap-2">
                  {target.external_url && !target.removed_at ? (
                    <a href={target.external_url} target="_blank" rel="noopener noreferrer" className={buttonVariants({ size: 'xs', variant: 'outline' })}>
                      <ExternalLink aria-hidden />
                      {t(dict.postDetail.openExternal, { platform: providerLabel(target.provider, dict) })}
                    </a>
                  ) : null}
                  {canPublish && can('posts.delete') && target.can_delete && !target.removed_at ? (
                    <Button type="button" size="xs" variant="outline" className="text-destructive hover:text-destructive" onClick={() => setDeleting(target)} disabled={deletePublished.isPending}>
                      <Trash2 aria-hidden />
                      {t(dict.deletePublished.action, { platform: providerLabel(target.provider, dict) })}
                    </Button>
                  ) : null}
                  {canPublish && can('posts.delete') && target.status === 'PUBLISHED' && !target.removed_at ? (
                    <Button type="button" size="xs" variant="ghost" onClick={() => setMarking(target)} disabled={markRemoved.isPending}>
                      <EyeOff aria-hidden />
                      {dict.deletePublished.mark}
                    </Button>
                  ) : null}
                  {canPublish && target.status === 'FAILED' ? (
                    <Button type="button" size="xs" variant="outline" onClick={() => retryTarget.mutate(target.id)} disabled={retryTarget.isPending}>
                      <RotateCw aria-hidden />
                      {dict.postDetail.actions.retryTarget}
                    </Button>
                  ) : null}
                  {canPublish && target.status === 'UNKNOWN' ? (
                    <Button type="button" size="xs" variant="outline" onClick={() => setResolving(target)}>
                      {dict.postDetail.actions.resolve}
                    </Button>
                  ) : null}
                  {canPublish && needsResendConfirmation(target) ? (
                    <Button type="button" size="xs" variant="outline" onClick={() => setResending(target)} disabled={retryTarget.isPending}>
                      <RotateCw aria-hidden />
                      {dict.postDetail.actions.resend}
                    </Button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="pd-caption" className="space-y-2">
        <Part id="pd-caption" className="text-sm font-medium">
          {dict.postDetail.caption}
        </Part>
        <VersionText postId={post.id} versionId={version.id} version={version} />
      </section>

      <ApprovalHistory postId={post.id} heading={Part} />

      <ReviewSheet request={reviewing} onClose={() => setReviewing(null)} />
      <SaveTemplateDialog
        open={savingTemplate}
        onOpenChange={setSavingTemplate}
        brandId={post.brand_id}
        content={{ body: version.caption, hashtags: version.hashtags, platform_overrides: version.platform_overrides }}
      />
      <ScheduleDialog
        open={scheduleOpen}
        onOpenChange={setScheduleOpen}
        postId={post.id}
        versionId={seen}
        targets={version.targets}
        notice={notice}
        accountNames={accountNames}
        reschedule={isScheduled}
        initialAt={firstScheduled}
      />
      <ConfirmDialog
        open={confirm === 'publish'}
        onOpenChange={(open) => (open ? undefined : setConfirm(null))}
        title={dict.composer.publishConfirmTitle}
        description={[t(dict.composer.publishConfirmBody, { count: version.targets.length }), notice].filter(Boolean).join(' ')}
        confirmLabel={dict.composer.publishConfirm}
        onConfirm={() => publishNow.mutate()}
        pending={publishNow.isPending}
      >
        {hasTerms(version.targets) ? <TermsFor targets={version.targets} /> : null}
      </ConfirmDialog>
      <ConfirmDialog
        open={confirm === 'cancel'}
        onOpenChange={(open) => setConfirm(open ? 'cancel' : null)}
        title={dict.postDetail.cancelConfirmTitle}
        description={dict.postDetail.cancelConfirmBody}
        confirmLabel={dict.postDetail.actions.cancel}
        onConfirm={() => cancel.mutate()}
        pending={cancel.isPending}
      />
      <ConfirmDialog
        open={confirm === 'delete'}
        onOpenChange={(open) => setConfirm(open ? 'delete' : null)}
        title={dict.postDetail.deleteConfirmTitle}
        description={deleteBody}
        confirmLabel={dict.postDetail.actions.delete}
        onConfirm={() => remove.mutate()}
        pending={remove.isPending}
      />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={t(dict.deletePublished.title, { platform: providerLabel(deleting?.provider ?? '', dict), account: deleting?.account_name ?? '' })}
        description={[
          t(dict.deletePublished.body, { platform: providerLabel(deleting?.provider ?? '', dict) }),
          deleting?.delete_first_comment ? dict.deletePublished.comment[deleting.delete_first_comment] : '',
        ].filter(Boolean).join(' ')}
        confirmLabel={t(dict.deletePublished.action, { platform: providerLabel(deleting?.provider ?? '', dict) })}
        onConfirm={() => deleting && deletePublished.mutate(deleting.id)}
        pending={deletePublished.isPending}
      />
      <ConfirmDialog
        open={marking !== null}
        onOpenChange={(open) => (open ? undefined : setMarking(null))}
        title={t(dict.deletePublished.markTitle, { platform: providerLabel(marking?.provider ?? '', dict), account: marking?.account_name ?? '' })}
        description={t(dict.deletePublished.markBody, { platform: providerLabel(marking?.provider ?? '', dict) })}
        confirmLabel={dict.deletePublished.mark}
        onConfirm={() => marking && markRemoved.mutate(marking.id)}
        pending={markRemoved.isPending}
      />
      <ConfirmDialog
        open={resending !== null}
        onOpenChange={(open) => (open ? undefined : setResending(null))}
        title={t(dict.postDetail.resendTitle, { account: resending?.account_name ?? '' })}
        description={dict.postDetail.resendBody}
        confirmLabel={dict.postDetail.actions.resend}
        onConfirm={() => resending && retryTarget.mutate(resending.id, { onSettled: () => setResending(null) })}
        pending={retryTarget.isPending}
      />
      {resolving ? (
        <ResolveDialog
          open
          onOpenChange={(open) => (open ? undefined : setResolving(null))}
          postId={post.id}
          targetId={resolving.id}
          accountName={resolving.account_name}
        />
      ) : null}
    </div>
  )
}

export function ApprovalHistory({ postId, heading: Part = 'h4' }: { postId: string; heading?: 'h3' | 'h4' }) {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const approvals = usePostApprovals(workspaceId, postId)
  const actions = dict.postDetail.historyActions as Record<string, string>
  return (
    <section aria-labelledby="pd-history" className="space-y-2">
      <Part id="pd-history" className="text-sm font-medium">
        {dict.postDetail.approvals}
      </Part>
      <RefreshFailed query={approvals} />
      {approvals.isPending ? (
        <LoadingState rows={2} />
      ) : unreadable(approvals) ? (
        <ErrorState compact error={approvals.error} onRetry={() => void approvals.refetch()} />
      ) : approvals.data.history.length === 0 ? (
        <p className="text-sm text-muted-foreground">{dict.postDetail.noHistory}</p>
      ) : (
        <ol className="space-y-2 border-s border-border ps-4">
          {[...approvals.data.history]
            .sort((a, b) => b.created_at.localeCompare(a.created_at))
            .map((entry) => (
              <li key={entry.id} className="text-sm">
                <p>
                  <span className="font-medium">{entry.actor_name ?? dict.postDetail.actorSystem}</span> · {actions[entry.action] ?? entry.action}
                  {entry.level > 0 ? <span className="text-muted-foreground"> · {t(dict.postDetail.level, { level: entry.level })}</span> : null}
                </p>
                <Time value={entry.created_at} className="tabular text-xs text-muted-foreground" />
                {entry.comment ? <p className="mt-1 rounded bg-muted/60 px-2 py-1 whitespace-pre-wrap">{entry.comment}</p> : null}
              </li>
            ))}
        </ol>
      )}
    </section>
  )
}
