import { describe, expect, it } from 'vitest'

import type { ApprovalHistoryEntry, PostDetail } from '@/lib/api/content-schemas'
import { LIST_STATUSES } from '@/lib/pages/post-list'
import { approvalRefusal, openApprovalRequest, reviewNote, rowReviewNote, stillPublished } from '@/lib/pages/post-review'

const entry = (action: string, at: string, comment = '') => ({ action, comment, created_at: at }) as ApprovalHistoryEntry

describe('openApprovalRequest', () => {
  const detail = (status: string, requests: { status: string; post_version_id: string }[]) => ({ post: { status }, version: { id: 'v2' }, approvals: requests }) as unknown as PostDetail
  it('is the pending request of the shown version', () => {
    const open = { status: 'pending', post_version_id: 'v2' }
    expect(openApprovalRequest(detail('PENDING_REVIEW', [{ status: 'superseded', post_version_id: 'v1' }, open]))).toBe(open)
  })
  it('is nothing once decided or for another version', () => {
    expect(openApprovalRequest(detail('APPROVED', [{ status: 'pending', post_version_id: 'v2' }]))).toBeNull()
    expect(openApprovalRequest(detail('PENDING_REVIEW', [{ status: 'pending', post_version_id: 'v1' }]))).toBeNull()
  })
})

describe('approvalRefusal', () => {
  const request = (different: boolean) => ({ id: 'r2', policy_snapshot: { require_different_approver: different } })
  const by = (action: string, user: string, id = 'r2') => ({ action, actor_user_id: user, approval_request_id: id }) as ApprovalHistoryEntry
  it('names the author only where another person has to approve', () => {
    expect(approvalRefusal(request(true), [by('submitted', 'me')], 'me')).toBe('self_approval_forbidden')
    expect(approvalRefusal(request(false), [by('submitted', 'me')], 'me')).toBeNull()
    expect(approvalRefusal(request(true), [by('submitted', 'other')], 'me')).toBeNull()
  })
  it('does not let one person approve two levels, but forgets earlier requests', () => {
    expect(approvalRefusal(request(true), [by('approved', 'me')], 'me')).toBe('already_approved')
    expect(approvalRefusal(request(false), [by('approved', 'me')], 'me')).toBe('already_approved')
    expect(approvalRefusal(request(true), [by('approved', 'me', 'r1'), by('submitted', 'me', 'r1')], 'me')).toBeNull()
  })
})

describe('reviewNote', () => {
  const history = [entry('submitted', '2026-01-01T00:00:00Z'), entry('rejected', '2026-01-02T00:00:00Z', 'wrong price')]
  it('stays while the post is corrected', () => {
    expect(reviewNote('REJECTED', history)).toEqual({ decision: 'rejected', comment: 'wrong price' })
    expect(reviewNote('DRAFT', [...history, entry('commented', '2026-01-03T00:00:00Z', 'x')])?.comment).toBe('wrong price')
  })
  it('goes once the post is sent again', () => {
    expect(reviewNote('DRAFT', [...history, entry('submitted', '2026-01-04T00:00:00Z')])).toBeNull()
    expect(reviewNote('APPROVED', history)).toBeNull()
  })
  it('reads a row without history: only a reason without a code is the reviewer’s', () => {
    expect(rowReviewNote({ status: 'DRAFT', status_reason: 'fix it' })).toEqual({ decision: 'changes_requested', comment: 'fix it' })
    expect(rowReviewNote({ status: 'REJECTED', status_reason: 'no' })?.decision).toBe('rejected')
    expect(rowReviewNote({ status: 'DRAFT', status_reason: 'edited', status_reason_code: 'content_edited_version' })).toBeNull()
  })
})

describe('stillPublished', () => {
  const target = (provider: string, status: string, can_delete: boolean, removed_at: string | null = null) => ({ provider, status, can_delete, removed_at })
  const targets = [target('facebook', 'PUBLISHED', true), target('tiktok', 'PUBLISHED', false), target('line', 'FAILED', false), target('x', 'PUBLISHED', true, '2026-01-01T00:00:00Z')]
  it('splits what is still on a platform by whether it can be deleted from here', () => {
    expect(stillPublished(targets, true)).toEqual({ deletable: ['facebook'], manual: ['tiktok'] })
    expect(stillPublished(targets, false)).toEqual({ deletable: [], manual: ['facebook', 'tiktok'] })
  })
})

it('keeps cancelled and expired posts in the drafts list', () => {
  expect(LIST_STATUSES.drafts).toEqual(expect.arrayContaining(['CANCELLED', 'EXPIRED']))
})
