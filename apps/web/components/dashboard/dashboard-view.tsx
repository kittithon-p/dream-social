'use client'

import { ArrowRight, CalendarDays, Check, ShieldAlert, ShieldCheck } from 'lucide-react'
import Link from 'next/link'

import { roleName } from '@/lib/pages/roles'
import { useApp } from '@/components/app/app-context'
import { ErrorState } from '@/components/common/states'
import { GettingStarted } from '@/components/onboarding/getting-started'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useCalendar } from '@/lib/api/content-hooks'
import { useAuditLogs, useMembers } from '@/lib/api/hooks'
import { formatDateTime, monthGrid } from '@/lib/datetime'
import { firstDayOfWeek, intlLocale, type Dictionary } from '@/lib/i18n'
import { dayOfMonth, monthRange } from '@/lib/pages/dashboard'
import { cn } from '@/lib/utils'

import { ActivityRow } from './activity-row'
import { PublishingWidgets } from './publishing-widgets'

type WidgetKey = keyof Dictionary['dashboard']['widgets']

/** Required dashboard widgets (MASTER_PROMPT §12) and the phase whose data feeds them. */
const WIDGETS: Array<{ key: WidgetKey; phase: number }> = [
  { key: 'engagement', phase: 6 },
  { key: 'apiCost', phase: 6 },
]

export function DashboardView() {
  const { dict, t, locale } = useI18n()
  const { user, workspaceSummary } = useApp()
  const today = formatDateTime(new Date(), { locale, timeZone: user.timezone, style: 'weekday-date' })

  return (
    <div className="space-y-10">
      <header className="flex flex-col gap-1 border-b border-border pb-6">
        <p className="text-sm text-muted-foreground">{t(dict.dashboard.todayIs, { date: today })}</p>
        <h1 className="text-2xl font-semibold tracking-tight">{t(dict.dashboard.greeting, { name: user.display_name || user.email })}</h1>
        <p className="text-sm text-muted-foreground">
          {workspaceSummary.name} · {t(dict.shell.roleLabel, { role: roleName({ name: workspaceSummary.role_name }, dict.roleNames) })}
        </p>
      </header>

      <GettingStarted />

      <section aria-labelledby="overview-heading" className="space-y-4">
        <h2 id="overview-heading" className="text-sm font-medium text-muted-foreground">
          {dict.dashboard.overview}
        </h2>
        <OverviewStats />
      </section>

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <RecentActivity />
        <SetupChecklist />
      </div>

      <section aria-labelledby="widgets-heading" className="space-y-4">
        <div className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:justify-between">
          <h2 id="widgets-heading" className="text-lg font-semibold">
            {dict.dashboard.widgetsTitle}
          </h2>
          <p className="text-sm text-muted-foreground">{dict.dashboard.widgetsNote}</p>
        </div>
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <MiniCalendar />
          <PublishingWidgets />
          {WIDGETS.map((widget) => (
            <PendingWidget key={widget.key} title={dict.dashboard.widgets[widget.key]} phase={widget.phase} />
          ))}
        </div>
      </section>
    </div>
  )
}

function StatTile({ label, children, footer }: { label: string; children: React.ReactNode; footer?: React.ReactNode }) {
  return (
    <div className="flex flex-col justify-between gap-4 rounded-lg border border-border bg-card p-5">
      <p className="text-sm text-muted-foreground">{label}</p>
      <div className="space-y-1">{children}</div>
      {footer ? <div className="text-sm">{footer}</div> : null}
    </div>
  )
}

function BigNumber({ value }: { value: number }) {
  return <p className="tabular text-3xl font-semibold tracking-tight">{value.toLocaleString()}</p>
}

function OverviewStats() {
  const { dict, t } = useI18n()
  const { user, workspaceId, can, brands, brandsQuery, workspaceSummary } = useApp()
  const canReadMembers = can('members.read')
  const members = useMembers(workspaceId, canReadMembers)

  const activeBrands = brands.filter((brand) => brand.status === 'active').length
  const archivedBrands = brands.length - activeBrands
  const activeMembers = members.data?.filter((member) => member.status === 'active').length ?? 0
  const suspendedMembers = (members.data?.length ?? 0) - activeMembers

  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatTile
        label={dict.dashboard.brands}
        footer={
          can('brands.read') ? (
            <Link href="/brands" className="inline-flex items-center gap-1 font-medium text-primary underline-offset-4 hover:underline">
              {dict.dashboard.manageBrands}
              <ArrowRight className="size-3.5 rtl:rotate-180" aria-hidden />
            </Link>
          ) : null
        }
      >
        {!can('brands.read') ? (
          <p className="text-sm text-muted-foreground">{dict.dashboard.noPermissionValue}</p>
        ) : brandsQuery.isPending ? (
          <Skeleton className="h-9 w-16" />
        ) : brandsQuery.isError ? (
          <ErrorState error={brandsQuery.error} onRetry={() => void brandsQuery.refetch()} compact />
        ) : (
          <>
            <BigNumber value={brands.length} />
            <p className="text-xs text-muted-foreground">{t(dict.dashboard.brandsDetail, { active: activeBrands, archived: archivedBrands })}</p>
          </>
        )}
      </StatTile>

      <StatTile
        label={dict.dashboard.members}
        footer={
          canReadMembers ? (
            <Link href="/team" className="inline-flex items-center gap-1 font-medium text-primary underline-offset-4 hover:underline">
              {dict.dashboard.manageTeam}
              <ArrowRight className="size-3.5 rtl:rotate-180" aria-hidden />
            </Link>
          ) : null
        }
      >
        {!canReadMembers ? (
          <p className="text-sm text-muted-foreground">{dict.dashboard.noPermissionValue}</p>
        ) : members.isPending ? (
          <Skeleton className="h-9 w-16" />
        ) : members.isError ? (
          <ErrorState error={members.error} onRetry={() => void members.refetch()} compact />
        ) : (
          <>
            <BigNumber value={members.data.length} />
            <p className="text-xs text-muted-foreground">{t(dict.dashboard.membersDetail, { active: activeMembers, suspended: suspendedMembers })}</p>
          </>
        )}
      </StatTile>

      <StatTile
        label={dict.dashboard.twoFactor}
        footer={
          user.totp_enabled ? null : (
            <Link href="/settings?tab=security" className="inline-flex items-center gap-1 font-medium text-primary underline-offset-4 hover:underline">
              {dict.dashboard.twoFactorSetup}
              <ArrowRight className="size-3.5 rtl:rotate-180" aria-hidden />
            </Link>
          )
        }
      >
        <p className={cn('flex items-center gap-2 text-lg font-semibold', user.totp_enabled ? 'text-success' : 'text-warning')}>
          {user.totp_enabled ? <ShieldCheck className="size-5" aria-hidden /> : <ShieldAlert className="size-5" aria-hidden />}
          {user.totp_enabled ? dict.dashboard.twoFactorOn : dict.dashboard.twoFactorOff}
        </p>
      </StatTile>

      <StatTile label={dict.dashboard.yourRole}>
        <p className="text-lg font-semibold">{roleName({ name: workspaceSummary.role_name }, dict.roleNames)}</p>
        <p className="font-mono text-xs text-muted-foreground">{workspaceSummary.role_key}</p>
      </StatTile>
    </div>
  )
}

function RecentActivity() {
  const { dict } = useI18n()
  const { workspaceId, can } = useApp()
  const allowed = can('audit.read')
  const audit = useAuditLogs(workspaceId, '', { enabled: allowed, limit: 8 })
  const entries = audit.data?.pages[0]?.data ?? []

  return (
    <section aria-labelledby="activity-heading" className="rounded-lg border border-border bg-card">
      <div className="flex items-center justify-between gap-4 border-b border-border px-5 py-4">
        <h2 id="activity-heading" className="font-semibold">
          {dict.dashboard.recentActivity}
        </h2>
        {allowed ? (
          <Link href="/activity" className="text-sm font-medium text-primary underline-offset-4 hover:underline">
            {dict.dashboard.viewAllActivity}
          </Link>
        ) : null}
      </div>
      <div className="px-5 py-2">
        {!allowed ? (
          <p className="py-6 text-sm text-muted-foreground">{dict.dashboard.activityNoPermission}</p>
        ) : audit.isPending ? (
          <div role="status" aria-busy="true" className="space-y-3 py-3">
            <span className="sr-only">{dict.common.loading}</span>
            {Array.from({ length: 4 }, (_, index) => (
              <Skeleton key={index} className="h-10 w-full" />
            ))}
          </div>
        ) : audit.isError ? (
          <ErrorState error={audit.error} onRetry={() => void audit.refetch()} compact className="my-3" />
        ) : entries.length === 0 ? (
          <p className="py-6 text-sm text-muted-foreground">{dict.dashboard.noActivity}</p>
        ) : (
          <ol className="divide-y divide-border">
            {entries.map((entry) => (
              <ActivityRow key={entry.id} entry={entry} />
            ))}
          </ol>
        )}
      </div>
    </section>
  )
}

function SetupChecklist() {
  const { dict, t } = useI18n()
  const { user, brands, brandsQuery, workspaceId, can } = useApp()
  const members = useMembers(workspaceId, can('members.read'))
  const steps = [
    { key: 'brand', label: dict.dashboard.setupBrand, done: brands.length > 0, href: '/brands/new', show: can('brands.manage') || brands.length > 0, loading: brandsQuery.isPending && can('brands.read') },
    { key: '2fa', label: dict.dashboard.setupTwoFactor, done: user.totp_enabled, href: '/settings?tab=security', show: true, loading: false },
    { key: 'team', label: dict.dashboard.setupTeam, done: (members.data?.length ?? 0) > 1, href: '/team?tab=invitations', show: can('members.manage'), loading: members.isPending && can('members.read') },
  ].filter((step) => step.show)
  const done = steps.filter((step) => step.done).length

  return (
    <section aria-labelledby="setup-heading" className="rounded-lg border border-border bg-card p-5">
      <h2 id="setup-heading" className="font-semibold">
        {dict.dashboard.setupTitle}
      </h2>
      <p className="mt-1 text-sm text-muted-foreground">{t(dict.dashboard.setupProgress, { done, total: steps.length })}</p>
      <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden>
        <div className="h-full rounded-full bg-primary" style={{ width: `${steps.length === 0 ? 0 : (done / steps.length) * 100}%` }} />
      </div>
      <ul className="mt-4 space-y-1">
        {steps.map((step) => (
          <li key={step.key}>
            {step.loading ? (
              <Skeleton className="h-9 w-full" />
            ) : step.done ? (
              <p className="flex min-h-9 items-center gap-3 rounded-md px-2 text-sm text-muted-foreground">
                <span className="flex size-5 items-center justify-center rounded-full bg-success-subtle text-success-subtle-foreground">
                  <Check className="size-3.5" aria-hidden />
                </span>
                <span className="line-through decoration-muted-foreground/50">{step.label}</span>
                <span className="sr-only">({dict.dashboard.setupDone})</span>
              </p>
            ) : (
              <Link href={step.href} className="flex min-h-9 items-center gap-3 rounded-md px-2 text-sm font-medium hover:bg-accent hover:text-accent-foreground">
                <span className="size-5 rounded-full border-2 border-dashed border-input" aria-hidden />
                <span className="flex-1">{step.label}</span>
                <ArrowRight className="size-4 text-muted-foreground rtl:rotate-180" aria-hidden />
              </Link>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}

function PendingWidget({ title, phase }: { title: string; phase: number }) {
  const { dict, t } = useI18n()
  return (
    <article className="flex min-h-36 flex-col justify-between gap-6 rounded-lg border border-dashed border-border bg-card/60 p-5">
      <div className="flex items-start justify-between gap-3">
        <h3 className="font-medium">{title}</h3>
        <span className="tabular shrink-0 rounded border border-border px-1.5 text-xs leading-5 text-muted-foreground">{t(dict.phase.badge, { phase })}</span>
      </div>
      <p className="text-sm text-muted-foreground">{t(dict.phase.availableIn, { phase })}</p>
    </article>
  )
}

function MiniCalendar() {
  const { dict, t, locale } = useI18n()
  const { user, workspaceId, selectedBrand, can } = useApp()
  const now = new Date()
  const month = useCalendar(workspaceId, can('posts.read') ? { ...monthRange(now, user.timezone), brand_id: selectedBrand?.id, timezone: user.timezone } : null)
  const postsPerDay = new Map<number, number>()
  for (const item of month.data ?? []) {
    const day = dayOfMonth(item.at, user.timezone)
    postsPerDay.set(day, (postsPerDay.get(day) ?? 0) + 1)
  }
  const firstDay = firstDayOfWeek(locale)
  const grid = monthGrid(now, user.timezone, firstDay)
  const monthLabel = formatDateTime(now, { locale, timeZone: user.timezone, style: 'month-year' })
  const weekdayFormatter = new Intl.DateTimeFormat(intlLocale(locale), { weekday: 'narrow', timeZone: 'UTC' })
  // 2023-12-31 was a Sunday.
  const weekdays = Array.from({ length: 7 }, (_, index) => weekdayFormatter.format(new Date(Date.UTC(2023, 11, 31 + firstDay + index))))

  return (
    <article className="rounded-lg border border-border bg-card p-5 md:row-span-2">
      <div className="flex items-start justify-between gap-3">
        <h3 className="flex items-center gap-2 font-medium">
          <CalendarDays className="size-4 text-muted-foreground" aria-hidden />
          {dict.dashboard.widgets.miniCalendar}
        </h3>
        <Link href="/calendar" className={cn(buttonVariants({ variant: 'ghost', size: 'xs' }), 'text-muted-foreground')}>
          {monthLabel}
        </Link>
      </div>
      <table className="mt-4 w-full table-fixed text-center text-sm" aria-label={monthLabel}>
        <thead>
          <tr>
            {weekdays.map((day, index) => (
              <th key={index} scope="col" className="pb-2 text-xs font-medium text-muted-foreground">
                {day}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {Array.from({ length: grid.cells.length / 7 }, (_, row) => (
            <tr key={row}>
              {grid.cells.slice(row * 7, row * 7 + 7).map((cell, index) => (
                <td key={index} className="p-0.5">
                  {cell.day ? (
                    <span
                      aria-current={cell.isToday ? 'date' : undefined}
                      className={cn(
                        'tabular relative mx-auto flex size-8 items-center justify-center rounded-md',
                        cell.isToday ? 'bg-primary font-semibold text-primary-foreground' : 'text-foreground',
                      )}
                    >
                      {cell.day}
                      {postsPerDay.has(cell.day) ? (
                        <>
                          <span className={cn('absolute bottom-0.5 size-1 rounded-full', cell.isToday ? 'bg-primary-foreground' : 'bg-primary')} aria-hidden />
                          <span className="sr-only">{t(dict.dashboardWidgets.postsOnDay, { count: postsPerDay.get(cell.day) ?? 0 })}</span>
                        </>
                      ) : null}
                    </span>
                  ) : null}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <p className="mt-4 border-t border-border pt-3 text-xs text-muted-foreground">{dict.dashboardWidgets.calendarHasPosts}</p>
    </article>
  )
}
