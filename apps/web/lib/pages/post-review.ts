import type { ApprovalHistoryEntry, ApprovalRequest, PostDetail, PostTarget } from '@/lib/api/content-schemas'

/** The open approval request of the version shown, which is what a reviewer decides on; null when there is none. */
export function openApprovalRequest(detail: Pick<PostDetail, 'post' | 'version' | 'approvals'>): ApprovalRequest | null {
  if (detail.post.status !== 'PENDING_REVIEW') return null
  return detail.approvals.find((request) => request.status === 'pending' && request.post_version_id === detail.version.id) ?? null
}

/**
 * Why the server would refuse this person's approval, as its error code, or null. Read from the history of the request;
 * asking for changes and rejecting stay possible.
 */
export function approvalRefusal(request: Pick<ApprovalRequest, 'id' | 'policy_snapshot'>, history: readonly ApprovalHistoryEntry[], userId: string): 'self_approval_forbidden' | 'already_approved' | null {
  const mine = history.filter((entry) => entry.approval_request_id === request.id && entry.actor_user_id === userId)
  if (request.policy_snapshot.require_different_approver === true && mine.some((entry) => entry.action === 'submitted')) return 'self_approval_forbidden'
  return mine.some((entry) => entry.action === 'approved') ? 'already_approved' : null
}

export interface ReviewNote {
  decision: 'rejected' | 'changes_requested'
  comment: string
}

/**
 * What the reviewer asked for, while the post is still being corrected. Read from the history: saving a correction
 * replaces the status reason of the post.
 */
export function reviewNote(status: string, history: readonly ApprovalHistoryEntry[]): ReviewNote | null {
  if (status !== 'DRAFT' && status !== 'REJECTED') return null
  const last = history
    .filter((entry) => ['submitted', 'approved', 'auto_approved', 'released', 'rejected', 'changes_requested'].includes(entry.action))
    .reduce<ApprovalHistoryEntry | null>((latest, entry) => (!latest || entry.created_at >= latest.created_at ? entry : latest), null)
  if (!last || (last.action !== 'rejected' && last.action !== 'changes_requested') || !last.comment) return null
  return { decision: last.action, comment: last.comment }
}

/** The same for a list row, which has no history: a reviewer's reason is the only one stored without a code. */
export function rowReviewNote(post: { status: string; status_reason?: string | null; status_reason_code?: string | null }): ReviewNote | null {
  if ((post.status !== 'DRAFT' && post.status !== 'REJECTED') || post.status_reason_code || !post.status_reason) return null
  return { decision: post.status === 'REJECTED' ? 'rejected' : 'changes_requested', comment: post.status_reason }
}

/** Destinations whose post is still on the platform, split by whether it can be deleted from here. */
export function stillPublished<T extends Pick<PostTarget, 'provider' | 'status' | 'removed_at' | 'can_delete'>>(targets: readonly T[], mayDelete: boolean): { deletable: string[]; manual: string[] } {
  const live = targets.filter((target) => target.status === 'PUBLISHED' && !target.removed_at)
  return {
    deletable: [...new Set(live.filter((target) => mayDelete && target.can_delete).map((target) => target.provider))],
    manual: [...new Set(live.filter((target) => !mayDelete || !target.can_delete).map((target) => target.provider))],
  }
}
