'use client'

import FullCalendar from '@fullcalendar/react'
import dayGridPlugin from '@fullcalendar/react/daygrid'
import interactionPlugin from '@fullcalendar/react/interaction'
import listPlugin from '@fullcalendar/react/list'
import classicTheme from '@fullcalendar/react/themes/classic'
import timeGridPlugin from '@fullcalendar/react/timegrid'
import { useMutation } from '@tanstack/react-query'
import Link from 'next/link'
import { useCallback, useMemo, useState } from 'react'
import { toast } from 'sonner'

import '@fullcalendar/react/skeleton.css'
import '@fullcalendar/react/themes/classic/theme.css'
import '@fullcalendar/react/themes/classic/palette.css'
import './calendar.css'

import { firstDayOfWeek, intlLocale } from '@/lib/i18n'
import { EventContent } from '@/components/calendar/event-content'
import { useApp, useViewerTimeZone } from '@/components/app/app-context'
import { GettingStarted } from '@/components/onboarding/getting-started'
import { PageHeader } from '@/components/common/page-header'
import { ErrorState, ForbiddenState } from '@/components/common/states'
import { PostDetailSheet } from '@/components/posts/post-detail-sheet'
import { RuleViolationList } from '@/components/posts/rule-violations'
import { BrandDot } from '@/components/posts/status-badge'
import { useInvalidateContent } from '@/components/posts/use-content-invalidate'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { contentApi } from '@/lib/api/content-endpoints'
import { useCalendar, useCampaigns } from '@/lib/api/content-hooks'
import { unreadable } from '@/lib/api/query-state'
import { clampRange, EMPTY_FILTERS, facetValues, matchesFilters, toCalendarEvents, type CalendarFilters } from '@/lib/composer/calendar'
import { providerLabel } from '@/lib/composer/capabilities'
import { ruleViolations, type RuleViolation } from '@/lib/composer/errors'
import { formatClock, formatPlainDate, formatPlainRange } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { ambiguousBrandNames } from '@/lib/pages/brands'
import { useAnswered } from '@/lib/hooks/use-answered'
import { useMediaQuery } from '@/lib/hooks/use-media-query'
import { useSlow } from '@/lib/hooks/use-slow'
import { CALENDAR_NOT_DRAWN_ON_SERVER, CALENDAR_WIDE, calendarFirstRange } from '@/lib/pages/calendar-range'
import { cn } from '@/lib/utils'

const PLUGINS = [dayGridPlugin, timeGridPlugin, listPlugin, interactionPlugin, classicTheme]

/** What the calendar hands to a formatter: the wall-clock parts in its time zone; months count from 0. */
interface CalendarMoment {
  year: number
  month: number
  day: number
  hour: number
  minute: number
}
const isoDay = (at: CalendarMoment) => new Date(Date.UTC(at.year, at.month, at.day)).toISOString().slice(0, 10)

interface Range {
  from: string
  to: string
}

export function CalendarView() {
  const { dict, t } = useI18n()
  const { can } = useApp()
  const timeZone = useViewerTimeZone()
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  return (
    <div className="space-y-6">
      <PageHeader
        title={dict.calendarPage.title}
        description={t(dict.calendarPage.subtitle, { timezone: timeZone })}
        actions={
          can('posts.draft') ? (
            <Link href="/posts/new" className={buttonVariants({ size: 'sm' })}>
              {dict.nav.items.createPost}
            </Link>
          ) : undefined
        }
      />
      <GettingStarted />
      <CalendarBoard />
    </div>
  )
}

function CalendarBoard() {
  const { dict, dir, t, locale } = useI18n()
  const { workspaceId, brands, selectedBrand, can } = useApp()
  const timeZone = useViewerTimeZone()
  const invalidate = useInvalidateContent()
  // Null while the server draws and while its drawing is taken over: the width is not known there.
  const wide = useMediaQuery(CALENDAR_WIDE, null)
  const narrow = wide === false
  // Asked for with the first drawing, not after it; the calendar names the same days once it is there.
  const [first] = useState(() => {
    const now = new Date()
    const firstDay = firstDayOfWeek(locale)
    return { wide: calendarFirstRange(now, timeZone, firstDay, 'dayGridMonth'), narrow: calendarFirstRange(now, timeZone, firstDay, 'listWeek') }
  })
  const [turnedTo, setRange] = useState<Range | null>(null)
  const range = turnedTo ?? (narrow ? first.narrow : first.wide)
  const [timeGrid, setTimeGrid] = useState(false)
  const [filters, setFilters] = useState<CalendarFilters>(EMPTY_FILTERS)
  const [openPost, setOpenPost] = useState<string | null>(null)
  const [violations, setViolations] = useState<RuleViolation[]>([])
  const [violationMessage, setViolationMessage] = useState('')

  const query = useCalendar(workspaceId, { ...range, brand_id: selectedBrand?.id, timezone: timeZone })
  // The server does not know the width: it draws the month and the phone's week, and the one that fits stays.
  const week = useCalendar(workspaceId, wide === null ? { ...first.narrow, brand_id: selectedBrand?.id, timezone: timeZone } : null)
  const campaigns = useCampaigns(workspaceId, selectedBrand?.id)
  // Posts this person may no longer see do not stay on the page.
  const loaded = unreadable(query) ? undefined : query.data
  const items = useMemo(() => loaded ?? [], [loaded])
  const facets = useMemo(() => facetValues(items), [items])
  const canReschedule = can('posts.schedule')
  const clock = ({ start }: { start: CalendarMoment }) => formatClock(`${start.hour}:${String(start.minute).padStart(2, '0')}`, locale)
  const shownBrands = useMemo(() => (selectedBrand ? [selectedBrand] : brands.filter((brand) => brand.status === 'active')), [brands, selectedBrand])
  const shortNames = useMemo(() => ambiguousBrandNames(shownBrands), [shownBrands])
  const drawn = useCallback(
    (list: typeof items) =>
      toCalendarEvents(
        list,
        brands.map((brand) => ({ id: brand.id, color: brand.color, name: brand.name })),
        { filters, canReschedule, untitled: dict.postList.untitled, shortNames },
      ),
    [brands, filters, canReschedule, dict, shortNames],
  )
  const events = useMemo(() => drawn(items), [drawn, items])
  const accountNames = useMemo(() => new Map(items.map((item) => [item.target_id, item.account_name])), [items])

  const reschedule = useMutation({
    mutationFn: ({ postId, at }: { postId: string; at: string; revert: () => void }) => contentApi.posts.schedule(workspaceId, postId, { mode: 'at', at }),
    onSuccess: async () => {
      setViolations([])
      toast.success(dict.calendarPage.rescheduled, { description: dict.calendarPage.rescheduleWholePost })
      await invalidate()
    },
    onError: (error, variables) => {
      variables.revert()
      const found = ruleViolations(error)
      setViolations(found)
      setViolationMessage(found.length > 0 ? errorMessage(error, dict) : '')
      toast.error(dict.calendarPage.rescheduleFailed, { description: errorMessage(error, dict) })
    },
  })

  const onDatesSet = useCallback((info: { start: Date; end: Date; view: { type: string } }) => {
    setTimeGrid(info.view.type.startsWith('timeGrid'))
    const next = clampRange(info.start, info.end)
    setRange((previous) => (previous?.from === next.from && previous.to === next.to ? previous : next))
  }, [])

  // The posts on the page are still those of the range or brand left behind.
  const stale = query.isPlaceholderData
  // Looking again at the same days is silent, and so is a short wait; only a long one is said.
  const slow = useSlow(query.isPending || stale)
  const countLine = (list: typeof items, pending: boolean) => {
    if (pending) return ''
    const count = list.filter((item) => matchesFilters(item, filters)).length
    return count === 0 ? dict.calendarPage.empty : t(dict.calendarPage.count, { count })
  }
  const counted = useAnswered(countLine(items, query.isPending), stale)
  const weekItems = (unreadable(week) ? undefined : week.data) ?? []

  const setFilter = (patch: Partial<CalendarFilters>) => setFilters((previous) => ({ ...previous, ...patch }))
  const statusLabels = dict.statuses as Record<string, string>

  const calendar = (small: boolean, list: typeof events, waiting: boolean) => (
    <div
      key={small ? 'narrow' : 'wide'}
      className={cn('ds-calendar rounded-lg border border-border bg-card p-2 sm:p-3', wide === null && (small ? 'md:hidden' : 'hidden md:block'), slow && stale && 'opacity-60 transition-opacity')}
      aria-busy={query.isFetching || reschedule.isPending}
    >
      <FullCalendar
        plugins={PLUGINS}
        initialView={small ? 'listWeek' : 'dayGridMonth'}
        headerToolbar={{ start: 'prev,next today', center: 'title', end: small ? 'listWeek,timeGridDay' : 'dayGridMonth,timeGridWeek,timeGridDay,listWeek' }}
        // The library writes some titles and hours in its own way (2026/12/28, 오후 03:46): here they are like every other page's.
        titleFormat={({ start, end }) => formatPlainRange(isoDay(start), isoDay(end ?? start), locale)}
        slotHeaderFormat={clock}
        locale={intlLocale(locale)}
        direction={dir}
        prevText={dict.calendarPage.prev}
        nextText={dict.calendarPage.next}
        todayText={dict.calendarPage.today}
        // Without these the library says "This week" and "list view" in English.
        todayHint={dict.calendarPage.today}
        prevHint={dict.calendarPage.prev}
        nextHint={dict.calendarPage.next}
        viewHint="$0"
        closeHint={dict.common.close}
        monthText={dict.calendarPage.views.dayGridMonth}
        weekTextLong={dict.calendarPage.views.timeGridWeek}
        dayText={dict.calendarPage.views.timeGridDay}
        listText={dict.calendarPage.views.listWeek}
        // A list that is not answered yet does not say that there is nothing in it.
        noEventsText={waiting ? '\u00a0' : dict.calendarPage.noEvents}
        moreLinkText={(count: number) => t(dict.calendarPage.more, { count })}
        timeZone={timeZone}
        firstDay={firstDayOfWeek(locale)}
        // The time grids scroll inside a fixed height; month and list grow with their content.
        height={timeGrid ? 720 : 'auto'}
        eventTimeFormat={clock}
        views={{
          // A day with many posts: scroll inside the grid, start at the working day, show posts side by side.
          timeGridWeek: { scrollTime: '07:00:00', slotEventOverlap: false, eventMaxStack: 3 },
          timeGridDay: { scrollTime: '07:00:00', slotEventOverlap: false, dayHeaderFormat: ({ start }) => formatPlainDate(isoDay(start), locale, 'weekday-date'), titleFormat: ({ start }) => formatPlainDate(isoDay(start), locale, 'long-date') },
          dayGridMonth: { titleFormat: ({ start }) => formatPlainDate(isoDay(start), locale, 'month-year') },
        }}
        dayMaxEvents={4}
        dayRowClass="ds-day-row"
        // The "+N more" box is drawn outside the calendar: give it the theme and keep it inside the window.
        popoverClass="ds-calendar ds-popover"
        nowIndicator
        allDaySlot={false}
        events={list}
        datesSet={wide === null ? undefined : onDatesSet}
        eventContent={(info: { timeText: string; view: { type: string }; event: { title: string; extendedProps: Record<string, unknown> } }) => {
          const { item, tag, label } = info.event.extendedProps as { item?: { account_name: string; provider: string; series_id?: string | null }; tag?: string; label?: string }
          return <EventContent provider={item?.provider ?? ''} timeText={info.timeText} tag={tag ?? ''} account={item?.account_name ?? ''} label={label ?? info.event.title} view={info.view.type} recurring={item?.series_id ? dict.series.recurring : undefined} />
        }}
        eventClick={(info) => {
          info.jsEvent.preventDefault()
          setOpenPost((info.event.extendedProps.item as { post_id: string }).post_id)
        }}
        eventInteractive
        eventDurationEditable={false}
        eventDrop={(info) => {
          const start = info.event.start
          if (!start) {
            info.revert()
            return
          }
          const item = info.event.extendedProps.item as { post_id: string }
          reschedule.mutate({ postId: item.post_id, at: start.toISOString(), revert: info.revert })
        }}
      />
    </div>
  )

  return (
    <div className="space-y-4">
      <fieldset className="grid gap-2 [&>*:not(legend)]:w-full sm:grid-cols-2 lg:grid-cols-4">
        <legend className="sr-only">{dict.calendarPage.filters}</legend>
        <Input
          type="search"
          value={filters.search}
          onChange={(event) => setFilter({ search: event.target.value })}
          placeholder={dict.calendarPage.search}
          aria-label={dict.calendarPage.search}
        />
        <NativeSelect aria-label={dict.calendarPage.platform} value={filters.providers[0] ?? ''} onChange={(event) => setFilter({ providers: event.target.value ? [event.target.value] : [] })}>
          <NativeSelectOption value="">{dict.calendarPage.allPlatforms}</NativeSelectOption>
          {facets.providers.map((provider) => (
            <NativeSelectOption key={provider} value={provider}>
              {providerLabel(provider, dict)}
            </NativeSelectOption>
          ))}
        </NativeSelect>
        <NativeSelect aria-label={dict.calendarPage.status} value={filters.statuses[0] ?? ''} onChange={(event) => setFilter({ statuses: event.target.value ? [event.target.value] : [] })}>
          <NativeSelectOption value="">{dict.calendarPage.allStatuses}</NativeSelectOption>
          {facets.statuses.map((status) => (
            <NativeSelectOption key={status} value={status}>
              {statusLabels[status] ?? status}
            </NativeSelectOption>
          ))}
        </NativeSelect>
        <NativeSelect aria-label={dict.calendarPage.campaign} value={filters.campaignId} onChange={(event) => setFilter({ campaignId: event.target.value })}>
          <NativeSelectOption value="">{dict.calendarPage.allCampaigns}</NativeSelectOption>
          {(campaigns.data ?? []).map((campaign) => (
            <NativeSelectOption key={campaign.id} value={campaign.id}>
              {campaign.name}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </fieldset>

      <div className="flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
        <p role="status" aria-live="polite" className="min-h-5">
          {slow ? (
            dict.calendarPage.loadingRange
          ) : wide === null ? (
            <>
              <span className="hidden md:inline">{counted}</span>
              <span className="md:hidden">{countLine(weekItems, week.isPending)}</span>
            </>
          ) : (
            counted
          )}
        </p>
        {shownBrands.length > 0 ? (
          <ul className="flex flex-wrap gap-3" aria-label={dict.calendarPage.legend}>
            {shownBrands.map((brand) => (
              <li key={brand.id} className="flex items-center gap-1.5">
                <BrandDot color={brand.color} />
                <bdi>{brand.name}</bdi>
                {shortNames.has(brand.id) ? <span className="font-mono text-xs">[{shortNames.get(brand.id)}]</span> : null}
              </li>
            ))}
          </ul>
        ) : null}
      </div>

      {unreadable(query) ? <ErrorState error={query.error} onRetry={() => void query.refetch()} /> : null}
      <RuleViolationList violations={violations} message={violationMessage} accountNames={accountNames} />

      {wide === null && CALENDAR_NOT_DRAWN_ON_SERVER.has(locale) ? (
        <div className="h-96 rounded-lg border border-border bg-card" aria-hidden />
      ) : (
        <>
          {wide === false ? null : calendar(false, events, false)}
          {wide === true ? null : calendar(true, wide === null ? drawn(weekItems) : events, wide === null ? week.isPending : query.isPending || stale)}
        </>
      )}
      <p className="text-xs text-muted-foreground">
        {canReschedule ? `${dict.calendarPage.notDraggable}. ` : ''}
        {dict.calendarPage.keyboardHint}
      </p>

      <PostDetailSheet postId={openPost} onOpenChange={(open) => (open ? undefined : setOpenPost(null))} />
    </div>
  )
}
