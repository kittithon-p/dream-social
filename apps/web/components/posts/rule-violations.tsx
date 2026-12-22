'use client'

import { TriangleAlert } from 'lucide-react'

import { issueText, violationText } from '@/lib/i18n/server-text'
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
  return (
    <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2.5 text-sm text-destructive-subtle-foreground">
      <p className="flex items-center gap-2 font-medium">
        <TriangleAlert className="size-4 shrink-0" aria-hidden />
        {dict.scheduleDialog.violationsTitle}
      </p>
      <ul className="space-y-1 ps-6">
        {violations.map((violation) => (
          <li key={violation.targetId} className="list-disc">
            <span className="font-medium">{accountNames.get(violation.targetId) ?? violation.account ?? violation.targetId.slice(0, 8)}</span>:{' '}
            {violation.items.map((item) => violationText(item, dict)).join(' · ')}
          </li>
        ))}
      </ul>
      {message ? <p className="text-xs opacity-90">{message}</p> : null}
    </div>
  )
}

/** Inline list of 422 content_invalid details (account → reason). */
export function ContentIssueList({ issues, accountNames }: { issues: ContentIssue[]; accountNames: ReadonlyMap<string, string> }) {
  const { dict } = useI18n()
  if (issues.length === 0) return null
  return (
    <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2.5 text-sm text-destructive-subtle-foreground">
      <p className="flex items-center gap-2 font-medium">
        <TriangleAlert className="size-4 shrink-0" aria-hidden />
        {dict.composer.issuesTitle}
      </p>
      <ul className="space-y-1 ps-6">
        {issues.map((issue) => (
          <li key={`${issue.accountId}.${issue.code}`} className="list-disc">
            <span className="font-medium">{issue.accountId ? (accountNames.get(issue.accountId) ?? issue.accountId.slice(0, 8)) : dict.composer.issueGeneral}</span>: {issueText(issue, dict)}
          </li>
        ))}
      </ul>
    </div>
  )
}
