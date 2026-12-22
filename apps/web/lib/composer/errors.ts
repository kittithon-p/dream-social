import { isApiError } from '@/lib/api/client'

/** Helpers that turn content-API error details into structured, displayable violations. */

export interface RuleViolation {
  targetId: string
  codes: string[]
}

/** 422 schedule_rule_violation: details map target_id → comma separated rule codes. */
export function ruleViolations(error: unknown): RuleViolation[] {
  if (!isApiError(error) || error.status !== 422 || error.code !== 'schedule_rule_violation') return []
  return Object.entries(error.details).map(([targetId, codes]) => ({
    targetId,
    codes: codes
      .split(',')
      .map((code) => code.trim())
      .filter(Boolean),
  }))
}

export interface ContentIssue {
  accountId: string
  code: string
  reason: string
}

/** 422 content_invalid: details map `<account_id>.<code>` (or a bare code) → Thai reason. */
export function contentIssues(error: unknown): ContentIssue[] {
  if (!isApiError(error) || error.status !== 422 || error.code !== 'content_invalid') return []
  return Object.entries(error.details).map(([key, reason]) => {
    const dot = key.lastIndexOf('.')
    return dot > 0 ? { accountId: key.slice(0, dot), code: key.slice(dot + 1), reason } : { accountId: '', code: key.replace(/^\./, ''), reason }
  })
}

/** 503 engine_unavailable: the scheduling/publishing engine is not configured yet. */
export function isEngineUnavailable(error: unknown): boolean {
  return isApiError(error) && error.status === 503 && error.code === 'engine_unavailable'
}

export function isVersionConflict(error: unknown): boolean {
  return isApiError(error) && error.status === 409 && error.code === 'version_conflict'
}

export function hasErrorCode(error: unknown, code: string): boolean {
  return isApiError(error) && error.code === code
}

/** 422 validation_failed details (field → message), empty otherwise. */
export function validationDetails(error: unknown): Record<string, string> {
  if (!isApiError(error) || error.status !== 422 || error.code !== 'validation_failed') return {}
  return error.details
}
