import { format, type Dictionary } from '@/lib/i18n'

/**
 * The server sends a code plus parameters; the sentences live in the dictionary. Each helper returns null (or the
 * given fallback) for a code this build does not know.
 */
export type Params = Record<string, unknown>

export function codeText(table: object, code: string | null | undefined, params: Params | null | undefined, dict: Dictionary): string | null {
  if (!code || !Object.hasOwn(table, code)) return null
  const text = format((table as Record<string, string>)[code] as string, params ?? {}, dict.meta.code)
  // A sentence with an unfilled placeholder is worse than no sentence.
  return /\{[A-Za-z0-9_]+\}/.test(text) ? null : text
}

export interface ServerIssue {
  code: string
  params?: Params | null
  capability?: string | null
  message?: string
}

/** A composer issue; capability problems are explained per platform when the dictionary has it. */
export function issueText(issue: ServerIssue, dict: Dictionary): string {
  if (issue.code === 'capability_partial' || issue.code === 'capability_not_supported') {
    const key = `${String(issue.params?.platform ?? '')}.${String(issue.params?.capability ?? issue.capability ?? '')}`
    const specific = codeText(dict.capabilityReasons, key, issue.params, dict)
    if (specific) return specific
  }
  return codeText(dict.issueCodes, issue.code, issue.params, dict) || issue.message || issue.code
}

export function violationText(violation: { code: string; params?: Params | null }, dict: Dictionary): string {
  return codeText(dict.ruleCodes, violation.code, violation.params, dict) ?? violation.code
}

/** Why a post or target is in its state: the translated code, else the server's stored sentence. */
export function statusReasonText(
  item: { status_reason_code?: string | null; status_reason_params?: Params | null; status_reason?: string | null },
  dict: Dictionary,
): string | null {
  return codeText(dict.statusReasons, item.status_reason_code, item.status_reason_params, dict) ?? item.status_reason ?? null
}
