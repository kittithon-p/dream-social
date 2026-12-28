import { isApiError } from '@/lib/api/client'
import type { PostPreview } from '@/lib/api/content-schemas'
import type { Params } from '@/lib/i18n/server-text'

/** Helpers that turn content-API errors into structured, displayable violations. */

export interface RuleViolation {
  targetId: string
  account?: string
  items: { code: string; params?: Params }[]
}

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value)
const records = (value: unknown): Record<string, unknown>[] => (Array.isArray(value) ? value.filter(isRecord) : [])

/** 422 schedule_rule_violation: params.violations lists {target_id, account, code, params}. */
export function ruleViolations(error: unknown): RuleViolation[] {
  if (!isApiError(error) || error.status !== 422 || error.code !== 'schedule_rule_violation') return []
  const byTarget = new Map<string, RuleViolation>()
  for (const entry of records(error.params.violations)) {
    const targetId = String(entry.target_id ?? '')
    const violation = byTarget.get(targetId) ?? { targetId, ...(entry.account ? { account: String(entry.account) } : {}), items: [] }
    violation.items.push({ code: String(entry.code ?? ''), ...(isRecord(entry.params) ? { params: entry.params } : {}) })
    byTarget.set(targetId, violation)
  }
  return [...byTarget.values()]
}

export interface ContentIssue {
  accountId: string
  code: string
  capability?: string
  params?: Params
}

/** 422 content_invalid: params.issues lists {social_account_id, code, capability, params}. */
export function contentIssues(error: unknown): ContentIssue[] {
  if (!isApiError(error) || error.status !== 422 || error.code !== 'content_invalid') return []
  return records(error.params.issues).map((entry) => ({
    accountId: entry.social_account_id ? String(entry.social_account_id) : '',
    code: String(entry.code ?? ''),
    ...(entry.capability ? { capability: String(entry.capability) } : {}),
    ...(isRecord(entry.params) ? { params: entry.params } : {}),
  }))
}

/** What the server would refuse about a version, known before anybody sends it. */
export function blockingIssues(preview: PostPreview | undefined): ContentIssue[] {
  if (!preview?.blocking) return []
  return preview.issues
    .filter((issue) => issue.severity === 'error')
    .map((issue) => ({ accountId: issue.social_account_id ?? '', code: issue.code, ...(issue.capability ? { capability: issue.capability } : {}), params: issue.params as Params }))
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
