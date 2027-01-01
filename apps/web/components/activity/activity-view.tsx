'use client'

import { ChevronDown, Filter, History as HistoryIcon, X } from 'lucide-react'
import { useRouter, useSearchParams } from 'next/navigation'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { Kept, Waiting } from '@/components/common/waiting'
import { actorLabel } from '@/components/dashboard/activity-row'
import { useI18n } from '@/components/providers/i18n-provider'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useAuditLogs } from '@/lib/api/hooks'
import { unreadable } from '@/lib/api/query-state'
import type { AuditLog } from '@/lib/api/schemas'
import { useAnswered } from '@/lib/hooks/use-answered'
import { actionLabel, targetName } from '@/lib/pages/audit'
import { cn } from '@/lib/utils'

const QUICK_FILTERS = ['auth.', 'user.', 'workspace.', 'brand.', 'website.', 'member.', 'invitation.', 'role.', 'api_key.'] as const

function sanitizePrefix(value: string): string {
  return value.trim().slice(0, 64)
}

export function ActivityView() {
  const { dict, t } = useI18n()
  const { can, user, workspaceId } = useApp()
  const router = useRouter()
  const searchParams = useSearchParams()
  const action = sanitizePrefix(searchParams.get('action') ?? '')
  const [draft, setDraft] = useState(action)
  const allowed = can('audit.read')
  const logs = useAuditLogs(workspaceId, action, { enabled: allowed, keep: true })
  // A kept list says nothing about further pages of its own.
  const more = useAnswered(logs.hasNextPage, logs.isPlaceholderData)

  function applyFilter(next: string) {
    const value = sanitizePrefix(next)
    setDraft(value)
    router.replace(value ? `/activity?action=${encodeURIComponent(value)}` : '/activity', { scroll: false })
  }

  if (!allowed) {
    return (
      <div className="space-y-6">
        <PageHeader title={dict.activity.title} description={dict.activity.subtitle} />
        <ForbiddenState permission="audit.read" />
      </div>
    )
  }

  const entries = logs.data?.pages.flatMap((page) => page.data) ?? []
  const nextPageError = logs.isFetchNextPageError ? logs.error : null
  const fetchNext = () => void logs.fetchNextPage()

  return (
    <div className="space-y-6">
      <PageHeader title={dict.activity.title} description={dict.activity.subtitle} />

      <div className="space-y-3">
        <form
          role="search"
          className="flex flex-col gap-2 sm:flex-row sm:items-end"
          onSubmit={(event) => {
            event.preventDefault()
            applyFilter(draft)
          }}
        >
          <div className="grid flex-1 gap-1.5 sm:max-w-sm">
            <label htmlFor="action-filter" className="text-sm font-medium">
              {dict.activity.filterLabel}
            </label>
            <Input
              id="action-filter"
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
              placeholder={dict.activity.filterPlaceholder}
              className="font-mono placeholder:font-sans"
              spellCheck={false}
              autoCapitalize="none"
              maxLength={64}
            />
          </div>
          <div className="flex gap-2">
            <Button type="submit" variant="outline">
              <Filter aria-hidden />
              {dict.common.apply}
            </Button>
            {action ? (
              <Button type="button" variant="ghost" onClick={() => applyFilter('')}>
                <X aria-hidden />
                {dict.common.clear}
              </Button>
            ) : null}
          </div>
        </form>
        <div role="group" aria-label={dict.activity.quickFilters} className="flex flex-wrap gap-1.5">
          {['', ...QUICK_FILTERS].map((prefix) => {
            const active = action === prefix
            return (
              <button
                key={prefix || 'all'}
                type="button"
                aria-pressed={active}
                onClick={() => applyFilter(prefix)}
                className={cn(
                  'min-h-7 rounded-full border px-3 font-mono text-xs transition-colors',
                  active ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-card text-muted-foreground hover:text-foreground',
                )}
              >
                {prefix ? `${prefix}*` : dict.activity.allActions}
              </button>
            )
          })}
        </div>
        <p className="text-xs text-muted-foreground">{t(dict.activity.timezoneNote, { timezone: user.timezone })}</p>
      </div>

      {logs.isPending ? (
        <LoadingState rows={6} />
      ) : unreadable(logs) ? (
        <ErrorState error={logs.error} onRetry={() => void logs.refetch()} />
      ) : entries.length === 0 && !more ? (
        <EmptyState icon={HistoryIcon} title={dict.activity.emptyTitle} description={dict.activity.emptyBody} />
      ) : (
        <Kept busy={logs.isPlaceholderData} className="space-y-4">
          <div className="overflow-x-auto rounded-lg border border-border bg-card">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="ps-5">{dict.activity.columns.time}</TableHead>
                  <TableHead>{dict.activity.columns.actor}</TableHead>
                  <TableHead>{dict.activity.columns.action}</TableHead>
                  <TableHead className="hidden md:table-cell">{dict.activity.columns.target}</TableHead>
                  <TableHead className="hidden lg:table-cell">{dict.activity.columns.ip}</TableHead>
                  <TableHead className="w-12 pe-5">
                    <span className="sr-only">{dict.activity.details}</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {entries.map((entry) => (
                  <AuditRow key={entry.id} entry={entry} />
                ))}
              </TableBody>
            </Table>
          </div>
          <div className="flex flex-col items-center gap-2" aria-live="polite">
            {more ? (
              <Button type="button" variant="outline" onClick={() => void logs.fetchNextPage()} disabled={logs.isFetchingNextPage || logs.isPlaceholderData} aria-busy={logs.isFetchingNextPage}>
                <Waiting pending={logs.isFetchingNextPage} label={dict.common.loadingMore}>{dict.common.loadMore}</Waiting>
              </Button>
            ) : (
              <p className="text-xs text-muted-foreground">{dict.common.endOfList}</p>
            )}
            {nextPageError ? <ErrorState error={nextPageError} onRetry={fetchNext} compact /> : null}
          </div>
        </Kept>
      )}
    </div>
  )
}

function AuditRow({ entry }: { entry: AuditLog }) {
  const { dict } = useI18n()
  const [open, setOpen] = useState(false)
  const label = actionLabel(entry.action, dict.audit)
  const name = targetName(entry.metadata)
  const metadataEntries = Object.keys(entry.metadata)
  const detailsId = `audit-${entry.id}`
  const actorType = entry.actor_type as keyof typeof dict.activity.actorTypes
  return (
    <>
      <TableRow>
        <TableCell className="ps-5 whitespace-nowrap">
          <Time value={entry.created_at} className="tabular text-sm" />
        </TableCell>
        <TableCell>
          <p className="max-w-52 truncate text-sm font-medium">{actorLabel(entry, dict)}</p>
          <p className="text-xs text-muted-foreground">
            {dict.activity.actorTypes[actorType] ?? entry.actor_type}
            {entry.actor_type === 'user' && entry.actor_email && entry.actor_name ? ` · ${entry.actor_email}` : ''}
          </p>
        </TableCell>
        <TableCell>
          {label ? (
            <span className="text-sm" title={entry.action}>
              {label}
            </span>
          ) : (
            <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{entry.action}</code>
          )}
          {name ? <p className="max-w-52 truncate text-xs text-muted-foreground">{name}</p> : null}
        </TableCell>
        <TableCell className="hidden md:table-cell">
          {entry.target_type ? (
            <span className="text-sm">
              <Badge variant="outline" className="font-mono">
                {entry.target_type}
              </Badge>
              {entry.target_id ? <span className="ms-2 font-mono text-xs text-muted-foreground">{entry.target_id.slice(0, 8)}</span> : null}
            </span>
          ) : (
            dict.common.dash
          )}
        </TableCell>
        <TableCell className="hidden font-mono text-xs text-muted-foreground lg:table-cell">{entry.ip || dict.common.dash}</TableCell>
        <TableCell className="pe-5 text-end">
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-expanded={open}
            aria-controls={detailsId}
            aria-label={`${dict.activity.details}: ${label ?? entry.action}`}
            onClick={() => setOpen((value) => !value)}
          >
            <ChevronDown className={cn('transition-transform', open && 'rotate-180')} aria-hidden />
          </Button>
        </TableCell>
      </TableRow>
      {open ? (
        <TableRow id={detailsId} className="bg-muted/40 hover:bg-muted/40">
          <TableCell colSpan={6} className="px-5 py-3">
            <dl className="grid gap-x-6 gap-y-1 text-xs sm:grid-cols-[10rem_minmax(0,1fr)]">
              <dt className="text-muted-foreground">{dict.activity.columns.action}</dt>
              <dd className="font-mono break-all">{entry.action}</dd>
              <dt className="text-muted-foreground">{dict.activity.columns.target}</dt>
              <dd className="font-mono break-all">{entry.target_type ? `${entry.target_type} ${entry.target_id}` : dict.common.dash}</dd>
              <dt className="text-muted-foreground">{dict.activity.columns.ip}</dt>
              <dd className="font-mono">{entry.ip || dict.common.dash}</dd>
              <dt className="text-muted-foreground">{dict.activity.details}</dt>
              <dd>
                {metadataEntries.length === 0 ? (
                  <span className="text-muted-foreground">{dict.activity.noMetadata}</span>
                ) : (
                  <pre className="overflow-x-auto rounded bg-background p-2 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(entry.metadata, null, 2)}</pre>
                )}
              </dd>
            </dl>
          </TableCell>
        </TableRow>
      ) : null}
    </>
  )
}