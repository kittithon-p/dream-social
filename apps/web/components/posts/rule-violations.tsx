'use client'

import { TriangleAlert } from 'lucide-react'

import { useI18n } from '@/components/providers/i18n-provider'
import type { ContentIssue, RuleViolation } from '@/lib/composer/errors'

/** Inline list of 422 schedule_rule_violation details (target → rule codes). */
export function RuleViolationList({
  violations,
  message,
  accountNames,
}: {
  violations: RuleViolation[]
  message?: string
  accountNames: ReadonlyMap<string, string>
}) {
  const { dict } = useI18n()
  if (violations.length === 0) return null
  const codes = dict.ruleCodes as Record<string, string>
  return (
    <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2.5 text-sm text-destructive-subtle-foreground">
      <p className="flex items-center gap-2 font-medium">
        <TriangleAlert className="size-4 shrink-0" aria-hidden />
        {dict.scheduleDialog.violationsTitle}
      </p>
      <ul className="space-y-1 pl-6">
        {violations.map((violation) => (
          <li key={violation.targetId} className="list-disc">
            <span className="font-medium">{accountNames.get(violation.targetId) ?? violation.targetId.slice(0, 8)}</span>:{' '}
            {violation.codes.map((code) => codes[code] ?? code).join(' · ')}
          </li>
        ))}
      </ul>
      {message ? <p className="text-xs opacity-90">{message}</p> : null}
    </div>
  )
}

/** Inline list of 422 content_invalid details (account → Thai reason). */
export function ContentIssueList({ issues, accountNames }: { issues: ContentIssue[]; accountNames: ReadonlyMap<string, string> }) {
  const { dict } = useI18n()
  if (issues.length === 0) return null
  return (
    <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2.5 text-sm text-destructive-subtle-foreground">
      <p className="flex items-center gap-2 font-medium">
        <TriangleAlert className="size-4 shrink-0" aria-hidden />
        {dict.composer.issuesTitle}
      </p>
      <ul className="space-y-1 pl-6">
        {issues.map((issue) => (
          <li key={`${issue.accountId}.${issue.code}`} className="list-disc">
            <span className="font-medium">{issue.accountId ? (accountNames.get(issue.accountId) ?? issue.accountId.slice(0, 8)) : dict.composer.issueGeneral}</span>: {issue.reason}
          </li>
        ))}
      </ul>
    </div>
  )
}
