'use client'

import { useParams, useRouter } from 'next/navigation'

import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { usePost } from '@/lib/api/content-hooks'
import { unreadable } from '@/lib/api/query-state'

import { PostDetailContent } from './post-detail-sheet'

/** /posts/[postId]: target of notification and email links. */
export function PostPage() {
  const { dict } = useI18n()
  const { postId } = useParams<{ postId: string }>()
  const { workspaceId, can } = useApp()
  const router = useRouter()
  const detail = usePost(workspaceId, can('posts.read') ? postId : null)
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  return (
    <div className="max-w-2xl space-y-6">
      <PageHeader title={dict.postDetail.title} />
      {detail.isPending ? (
        <LoadingState rows={5} />
      ) : unreadable(detail) ? (
        <ErrorState error={detail.error} onRetry={() => void detail.refetch()} />
      ) : (
        <div className="rounded-lg border border-border bg-card">
          <PostDetailContent page detail={detail.data} onClose={() => router.push('/drafts')} />
        </div>
      )}
    </div>
  )
}
