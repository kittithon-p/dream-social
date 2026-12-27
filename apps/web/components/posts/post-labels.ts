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
export const CANCELLABLE_STATUSES = new Set(['SCHEDULED', 'QUEUED', 'PAUSED'])
/** Statuses autosave may PATCH without resetting an approval. */
export const AUTOSAVE_STATUSES = new Set(['DRAFT', 'REJECTED'])
/** Editing these resets approval and cancels scheduled targets. */
export const RESET_ON_EDIT_STATUSES = new Set(['PENDING_REVIEW', 'APPROVED', 'SCHEDULED', 'QUEUED', 'PAUSED'])

export function isApprovedCurrent(post: Pick<Post, 'approved_version_id' | 'current_version_id'>): boolean {
  return post.approved_version_id !== null && post.approved_version_id === post.current_version_id
}

export function canSchedule(post: Pick<Post, 'status' | 'approved_version_id' | 'current_version_id'>): boolean {
  return isApprovedCurrent(post) && SCHEDULABLE_STATUSES.has(post.status)
}

/** What has to happen before the composer can schedule or publish; null when it can be done now. */
export function scheduleWaitsFor(post: Pick<Post, 'status' | 'approved_version_id' | 'current_version_id'> | null, dirty: boolean): 'submit' | 'save' | 'approval' | 'queued' | null {
  if (!post) return 'submit'
  // Saving these sends the new text for approval again by itself.
  if (dirty) return RESET_ON_EDIT_STATUSES.has(post.status) ? 'save' : 'submit'
  if (canSchedule(post)) return null
  if (post.status === 'QUEUED') return 'queued'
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
