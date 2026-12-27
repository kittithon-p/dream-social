import type { Post } from '@/lib/api/content-schemas'

/** Human label of a post: its title, else the first caption line, else the fallback. */
export function postLabel(post: Pick<Post, 'title'> & { caption?: string; caption_excerpt?: string }, fallback: string): string {
  const title = post.title.trim()
  if (title) return title
  const line = (post.caption ?? post.caption_excerpt ?? '').trim().split('\n')[0]?.trim()
  return line ? (line.length > 80 ? `${line.slice(0, 80)}…` : line) : fallback
}

export const EDITABLE_STATUSES = new Set(['DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'SCHEDULED', 'QUEUED', 'PAUSED', 'FAILED', 'CANCELLED', 'EXPIRED'])
export const SUBMITTABLE_STATUSES = new Set(['DRAFT', 'REJECTED', 'FAILED', 'CANCELLED', 'EXPIRED'])
export const SCHEDULABLE_STATUSES = new Set(['APPROVED', 'SCHEDULED', 'PAUSED', 'CANCELLED', 'FAILED', 'EXPIRED'])
/** Not approved, but whoever holds posts.publish may publish or schedule them all the same (internal/posts/schedule.go releasable). */
export const RELEASABLE_STATUSES = new Set(['DRAFT', 'PENDING_REVIEW', 'REJECTED', 'FAILED', 'CANCELLED', 'EXPIRED'])
export const CANCELLABLE_STATUSES = new Set(['SCHEDULED', 'QUEUED', 'PAUSED'])
/** Statuses autosave may PATCH without resetting an approval. */
export const AUTOSAVE_STATUSES = new Set(['DRAFT', 'REJECTED'])
/** Statuses with a time, which a change of the content cancels. */
export const TIMED_STATUSES = new Set(['SCHEDULED', 'QUEUED', 'PAUSED'])
/** Editing these resets approval and cancels scheduled targets. */
export const RESET_ON_EDIT_STATUSES = new Set(['PENDING_REVIEW', 'APPROVED', 'SCHEDULED', 'QUEUED', 'PAUSED'])

export function isApprovedCurrent(post: Pick<Post, 'approved_version_id' | 'current_version_id'>): boolean {
  return post.approved_version_id !== null && post.approved_version_id === post.current_version_id
}

/** Whether the server would take the post now. mayPublish: the person holds posts.publish, so no approval is needed. */
export function canSchedule(post: Pick<Post, 'status' | 'approved_version_id' | 'current_version_id'>, mayPublish = false): boolean {
  return (isApprovedCurrent(post) && SCHEDULABLE_STATUSES.has(post.status)) || (mayPublish && RELEASABLE_STATUSES.has(post.status))
}

/** What the person overrides by publishing a post nobody approved. */
export function releaseNotice(post: Pick<Post, 'status'> | null | undefined, copy: { releaseWaiting: string; releaseRejected: string }): string | null {
  return post?.status === 'PENDING_REVIEW' ? copy.releaseWaiting : post?.status === 'REJECTED' ? copy.releaseRejected : null
}

/**
 * What has to happen before the composer can schedule or publish; null when it can be done now. For somebody who may
 * publish that is almost always: what is unsaved is saved first, and no approval is needed. dirty: something is unsaved.
 * edited: more than the name of the post is, so saving takes it out of the queue.
 */
export function scheduleWaitsFor(post: Pick<Post, 'status' | 'approved_version_id' | 'current_version_id'> | null, { dirty, edited }: { dirty: boolean; edited: boolean }, mayPublish = false): 'submit' | 'save' | 'approval' | 'queued' | null {
  if (post?.status === 'QUEUED' && !edited) return 'queued'
  if (mayPublish) return null
  if (!post) return 'submit'
  // Saving these sends the new text for approval again by itself.
  if (dirty) return RESET_ON_EDIT_STATUSES.has(post.status) ? 'save' : 'submit'
  if (canSchedule(post)) return null
  return SUBMITTABLE_STATUSES.has(post.status) ? 'submit' : 'approval'
}

/** After a save: the post is already where sending it for approval would take it, because editing it sent it again by itself. */
export function sentBySaving(post: Pick<Post, 'status'>): boolean {
  return !SUBMITTABLE_STATUSES.has(post.status)
}

/** UNKNOWN because the platform could not confirm the first attempt: only an explicit single-target retry resends it. */
export function needsResendConfirmation(target: { status: string; last_error_code: string | null }): boolean {
  return target.status === 'UNKNOWN' && target.last_error_code === 'resend_needs_confirmation'
}
