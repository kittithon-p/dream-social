'use client'

import { useQueries } from '@tanstack/react-query'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { useI18n } from '@/components/providers/i18n-provider'
import { postPreviewQuery } from '@/lib/api/content-hooks'
import type { PostDetail } from '@/lib/api/content-schemas'

import { postLabel } from './post-labels'
import { VersionText } from './version-text'

/**
 * Drafts that go onto the schedule without an approval: whoever releases them reads what each account gets first.
 * `withApproved`: approved posts are planned along with them, which need no reading.
 */
export function ReleaseDrafts({ drafts, withApproved, confirmLabel, pending, onConfirm, onClose }: { drafts: PostDetail[]; withApproved: boolean; confirmLabel: string; pending: boolean; onConfirm: () => void; onClose: () => void }) {
  const { dict } = useI18n()
  const { workspaceId } = useApp()
  const ready = useQueries({
    queries: drafts.map(({ post, version }) => postPreviewQuery(workspaceId, post.id, version.id)),
    // A draft the server refuses says why and does not hold up the others.
    combine: (previews) => previews.every((preview) => preview.data !== undefined) && (withApproved || previews.some((preview) => preview.data?.blocking === false)),
  })
  return (
    <ConfirmDialog
      open={drafts.length > 0}
      onOpenChange={(open) => (open ? undefined : onClose())}
      title={dict.bulk.releaseTitle}
      description={dict.bulk.releaseBody}
      confirmLabel={confirmLabel}
      onConfirm={onConfirm}
      pending={pending}
      ready={ready}
      destructive={false}
    >
      <ul className="space-y-4">
        {drafts.map(({ post, version }) => (
          <li key={post.id} className="space-y-2">
            <h3 dir="auto" className="text-sm font-semibold break-words">
              {postLabel({ title: post.title, caption: version.caption }, dict.postList.untitled)}
            </h3>
            <VersionText postId={post.id} versionId={version.id} version={version} issues />
          </li>
        ))}
      </ul>
    </ConfirmDialog>
  )
}
