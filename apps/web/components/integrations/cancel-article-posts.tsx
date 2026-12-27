'use client'

import { useMutation, useQuery } from '@tanstack/react-query'
import { XCircle } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { BulkFailures, useBulkOutcome } from '@/components/posts/bulk-results'
import { postLabel } from '@/components/posts/post-labels'
import { StatusBadge } from '@/components/posts/status-badge'
import { useInvalidateContent } from '@/components/posts/use-content-invalidate'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { bulkApi, type BulkResult } from '@/lib/api/bulk'
import type { PostStatus } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'

/** Shows which posts of an article are still on the way and stops them all, after asking. */
export function CancelArticlePosts({ articleId }: { articleId: string }) {
  const { can } = useApp()
  // Stopping scheduled posts takes the right to schedule and to delete, as the server requires.
  if (!can('posts.schedule') || !can('posts.delete')) return null
  return <Panel articleId={articleId} />
}

function Panel({ articleId }: { articleId: string }) {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const copy = dict.cancelArticle
  const invalidate = useInvalidateContent()
  const outcome = useBulkOutcome()
  const id = useId()
  const [asking, setAsking] = useState(false)
  const [reason, setReason] = useState('')
  const [failures, setFailures] = useState<BulkResult[]>([])
  const query = useQuery({ queryKey: ['workspaces', workspaceId, 'articles', articleId, 'scheduled-posts'], queryFn: () => bulkApi.articlePosts(workspaceId, articleId) })
  const cancel = useMutation({
    mutationFn: () => bulkApi.cancelArticlePosts(workspaceId, articleId, reason.trim() || undefined),
    onSuccess: async ({ results }) => {
      setAsking(false)
      outcome(results, setFailures)
      await query.refetch()
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  if (query.isPending) return <LoadingState rows={1} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} compact />
  const posts = query.data.posts
  const titleOf = (postId: string) => postLabel(posts.find((post) => post.post_id === postId) ?? { title: '' }, dict.postList.untitled)
  if (posts.length === 0) return <BulkFailures rows={failures} label={titleOf} onClose={() => setFailures([])} />
  return (
    <section aria-labelledby={`${id}-title`} className="space-y-2 rounded-md border border-border p-3">
      <h4 id={`${id}-title`} className="text-sm font-medium">
        {t(copy.title, { count: posts.length })}
      </h4>
      <RefreshFailed query={query} />
      <ul className="space-y-1">
        {posts.map((post) => (
          <li key={post.post_id} className="flex items-center gap-2">
            <span dir="auto" className="min-w-0 flex-1 truncate">
              {postLabel(post, dict.postList.untitled)}
            </span>
            <StatusBadge status={post.status as PostStatus} />
          </li>
        ))}
      </ul>
      {asking ? (
        <div className="space-y-2">
          <p role="alert" className="text-sm">
            {t(copy.confirm, { count: posts.length })}
          </p>
          <Label htmlFor={`${id}-reason`} className="text-xs font-normal">
            {copy.reason}
          </Label>
          <Input id={`${id}-reason`} value={reason} maxLength={500} onChange={(event) => setReason(event.target.value)} />
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" size="sm" variant="outline" onClick={() => setAsking(false)} disabled={cancel.isPending}>
              {dict.common.cancel}
            </Button>
            <Button type="button" size="sm" variant="destructive" onClick={() => cancel.mutate()} disabled={cancel.isPending}>
              <XCircle aria-hidden />
              {copy.action}
            </Button>
          </div>
        </div>
      ) : (
        <Button type="button" size="sm" variant="outline" className="text-destructive hover:text-destructive" onClick={() => setAsking(true)}>
          <XCircle aria-hidden />
          {copy.action}
        </Button>
      )}
      <BulkFailures rows={failures} label={titleOf} onClose={() => setFailures([])} />
    </section>
  )
}
