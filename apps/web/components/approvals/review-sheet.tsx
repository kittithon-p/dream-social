'use client'

import { useMutation, useQuery } from '@tanstack/react-query'
import { Loader2, MessageSquare, X } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { issueText } from '@/lib/i18n/server-text'
import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useInvalidateContent } from '@/components/posts/use-content-invalidate'
import { ProviderMark } from '@/components/posts/status-badge'
import { postLabel } from '@/components/posts/post-labels'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import { contentApi } from '@/lib/api/content-endpoints'
import { usePost, usePostApprovals } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import type { ApprovalRequest, PostDetail } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { changedFields, diffText, previousVersion } from '@/lib/composer/diff'
import { errorMessage } from '@/lib/errors'
import { createDecisionCommentSchema } from '@/lib/forms/content-schemas'
import { approvalRefusal } from '@/lib/pages/post-review'

export function ReviewSheet({ request, onClose }: { request: ApprovalRequest | null; onClose: () => void }) {
  const { dict } = useI18n()
  return (
    <Sheet open={request !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <SheetContent side="right" className="w-full gap-0 overflow-y-auto sm:max-w-xl">
        <SheetHeader className="border-b border-border">
          <SheetTitle>{dict.approvalsPage.reviewTitle}</SheetTitle>
          <SheetDescription className="sr-only">{dict.approvalsPage.reviewTitle}</SheetDescription>
        </SheetHeader>
        {request ? <ReviewBody key={request.id} request={request} onClose={onClose} /> : null}
      </SheetContent>
    </Sheet>
  )
}

function ReviewBody({ request, onClose }: { request: ApprovalRequest; onClose: () => void }) {
  const { workspaceId } = useApp()
  const detail = usePost(workspaceId, request.post_id)
  if (detail.isPending) return <LoadingState className="p-4" rows={5} />
  if (unreadable(detail)) return <ErrorState className="m-4" error={detail.error} onRetry={() => void detail.refetch()} />
  return (
    <>
      <RefreshFailed className="mx-4 mt-4" query={detail} />
      <ReviewContent request={request} detail={detail.data} onClose={onClose} />
    </>
  )
}

type Decision = 'approve' | 'reject' | 'changes'

function ReviewContent({ request, detail, onClose }: { request: ApprovalRequest; detail: PostDetail; onClose: () => void }) {
  const router = useRouter()
  const { dict, t } = useI18n()
  const { workspaceId, user, can } = useApp()
  const invalidate = useInvalidateContent()
  const refusalId = useId()
  const approvals = usePostApprovals(workspaceId, request.post_id)
  // After a failed refresh the older history may miss an approval given from another tab.
  const history = approvals.isError ? undefined : approvals.data?.history
  const refusal = history ? approvalRefusal(request, history, user.id) : null
  const [comment, setComment] = useState('')
  const [commentError, setCommentError] = useState<string>()
  const [failure, setFailure] = useState<string | null>(null)

  // Review the version the request is bound to, not whatever is current now.
  const version = detail.versions.find((entry) => entry.id === request.post_version_id) ?? (detail.version.id === request.post_version_id ? detail.version : null)
  const previous = version ? previousVersion(detail.versions, version.id) : null
  const fields = version ? changedFields(previous, version) : []
  const parts = version && previous ? diffText(previous.caption, version.caption) : []

  const preview = useQuery({
    queryKey: [...contentKeys.post(workspaceId, request.post_id), 'preview', request.post_version_id],
    queryFn: () => contentApi.posts.preview(workspaceId, request.post_id, request.post_version_id),
  })

  const decide = useMutation({
    mutationFn: ({ decision, text }: { decision: Decision; text: string }) => {
      const hash = request.content_hash
      if (decision === 'approve') return contentApi.approvals.approve(workspaceId, request.post_id, { content_hash: hash, ...(text ? { comment: text } : {}) })
      if (decision === 'reject') return contentApi.approvals.reject(workspaceId, request.post_id, { content_hash: hash, comment: text })
      return contentApi.approvals.requestChanges(workspaceId, request.post_id, { content_hash: hash, comment: text })
    },
    onSuccess: async (_result, { decision }) => {
      toast.success(
        decision === 'approve' ? dict.approvalsPage.approved : decision === 'reject' ? dict.approvalsPage.rejected : dict.approvalsPage.changesRequested,
        // An approved post still has to be scheduled or published: offer the way there.
        decision === 'approve' ? { duration: 8000, action: { label: dict.approvalsPage.openPost, onClick: () => router.push(`/posts/${request.post_id}`) } } : undefined,
      )
      onClose()
      await invalidate()
    },
    onError: async (error) => {
      setFailure(errorMessage(error, dict))
      await invalidate()
    },
  })

  const submit = (decision: Decision) => {
    const parsed = createDecisionCommentSchema(dict, decision !== 'approve').safeParse({ comment })
    if (!parsed.success) {
      setCommentError(parsed.error.issues[0]?.message)
      return
    }
    setCommentError(undefined)
    setFailure(null)
    decide.mutate({ decision, text: parsed.data.comment.trim() })
  }

  const fieldLabels = dict.approvalsPage.fields
  const targetNames = new Map((version?.targets ?? []).map((target) => [target.social_account_id, target.account_name]))

  return (
    <div className="space-y-6 p-4 text-sm">
      <p dir="auto" className="font-medium">{postLabel({ title: detail.post.title, caption: version?.caption ?? '' }, dict.postList.untitled)}</p>
      {!version ? <FormError message={dict.states.errorTitle} /> : null}

      <section className="space-y-2" aria-labelledby="review-changes">
        <h3 id="review-changes" className="font-semibold">
          {dict.approvalsPage.changes}
        </h3>
        {!previous ? (
          <>
            <p className="text-muted-foreground">{dict.approvalsPage.noPrevious}</p>
            <p className="rounded-md border border-border bg-muted/40 p-3 whitespace-pre-wrap">{version?.caption}</p>
          </>
        ) : (
          <>
            {fields.length > 0 ? <p className="text-muted-foreground">{t(dict.approvalsPage.changedFields, { fields: fields.map((field) => fieldLabels[field]).join(', ') })}</p> : null}
            {fields.includes('caption') ? (
              <p className="rounded-md border border-border bg-muted/40 p-3 whitespace-pre-wrap">
                {parts.map((part, index) =>
                  part.type === 'added' ? (
                    <ins key={index} className="bg-success-subtle text-success-subtle-foreground no-underline">
                      <span className="sr-only">{dict.approvalsPage.added}: </span>
                      {part.text}
                    </ins>
                  ) : part.type === 'removed' ? (
                    <del key={index} className="bg-destructive-subtle text-destructive-subtle-foreground">
                      <span className="sr-only">{dict.approvalsPage.removed}: </span>
                      {part.text}
                    </del>
                  ) : (
                    <span key={index}>{part.text}</span>
                  ),
                )}
              </p>
            ) : (
              <p className="text-muted-foreground">{dict.approvalsPage.noChanges}</p>
            )}
          </>
        )}
      </section>

      <section className="space-y-2" aria-labelledby="review-preview">
        <h3 id="review-preview" className="font-semibold">
          {dict.approvalsPage.renderedPreview}
        </h3>
        <RefreshFailed query={preview} />
        {preview.isPending ? (
          <LoadingState rows={2} />
        ) : unreadable(preview) ? (
          <ErrorState compact error={preview.error} onRetry={() => void preview.refetch()} />
        ) : (
          preview.data.targets.map((target) => (
            <div key={target.social_account_id} className="space-y-1 rounded-md border border-border p-3">
              <p className="flex items-center gap-2 font-medium">
                <ProviderMark provider={target.provider} />
                <bdi>{target.account_name || targetNames.get(target.social_account_id)}</bdi>
              </p>
              <p className="whitespace-pre-wrap">{target.caption}</p>
              {target.link_url ? <p className="text-xs break-all text-muted-foreground">{target.link_url}</p> : null}
              {target.first_comment ? <p className="text-xs whitespace-pre-wrap text-muted-foreground">{target.first_comment}</p> : null}
              {target.issues.map((issue) => (
                <p key={issue.code} className="text-xs text-destructive">
                  {issueText(issue, dict)}
                </p>
              ))}
            </div>
          ))
        )}
        {version && version.media.length > 0 ? (
          <ul className="flex flex-wrap gap-2">
            {version.media.map((media) => (
              <li key={`${media.media_asset_id}-${media.position}`}>
                {media.url && media.kind !== 'video' ? (
                  // eslint-disable-next-line @next/next/no-img-element -- signed, short-lived media URL
                  <img src={media.url} alt={media.alt_text} className="size-24 rounded-md border border-border object-cover" />
                ) : media.url ? (
                  <video src={media.url} controls className="h-24 rounded-md border border-border" aria-label={media.alt_text || media.kind} />
                ) : (
                  <span className="text-xs text-muted-foreground">{media.alt_text || media.kind}</span>
                )}
              </li>
            ))}
          </ul>
        ) : null}
      </section>

      {can('posts.approve') ? (
        <div className="space-y-3 border-t border-border pt-4">
          <FormError message={failure} />
          <Field label={dict.approvalsPage.comment} hint={dict.approvalsPage.commentHint} error={commentError}>
            {(control) => <Textarea {...control} value={comment} maxLength={4000} onChange={(event) => setComment(event.target.value)} />}
          </Field>
          {approvals.isError ? <ErrorState compact error={approvals.error} onRetry={() => void approvals.refetch()} /> : null}
          {refusal ? (
            <p id={refusalId} className="text-muted-foreground">
              {dict.errors.codes[refusal]}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            <Button type="button" disabled={decide.isPending || !version || !history || refusal !== null} aria-describedby={refusal ? refusalId : undefined} onClick={() => submit('approve')}>
              {decide.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
              {dict.approvalsPage.approve}
            </Button>
            <Button type="button" variant="outline" disabled={decide.isPending} onClick={() => submit('changes')}>
              <MessageSquare aria-hidden />
              {dict.approvalsPage.requestChanges}
            </Button>
            <Button type="button" variant="destructive" disabled={decide.isPending} onClick={() => submit('reject')}>
              <X aria-hidden />
              {dict.approvalsPage.reject}
            </Button>
          </div>
        </div>
      ) : (
        <p className="text-muted-foreground">{dict.approvalsPage.cannotApprove}</p>
      )}
    </div>
  )
}
