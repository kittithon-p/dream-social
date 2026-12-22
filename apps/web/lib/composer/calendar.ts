import type { CalendarItem } from '@/lib/api/content-schemas'

/** Mapping of GET /calendar items to FullCalendar events, plus client-side filters. */

/** Target statuses that can be moved by drag & drop (the engine reschedules SCHEDULED/PAUSED targets). */
export const RESCHEDULABLE_STATUSES = new Set(['SCHEDULED', 'PAUSED'])

export interface CalendarFilters {
  providers: readonly string[]
  statuses: readonly string[]
  campaignId: string
  search: string
}

export const EMPTY_FILTERS: CalendarFilters = { providers: [], statuses: [], campaignId: '', search: '' }

export interface BrandColor {
  id: string
  color: string
  name: string
}

export interface CalendarEventInput {
  id: string
  title: string
  start: string
  allDay: false
  color: string
  contrastColor: string
  editable: boolean
  className: string
  extendedProps: { item: CalendarItem; brandName: string }
}

const FALLBACK_COLOR = '#354FCC'

/** Relative luminance-based text color (WCAG): dark text on light brand colors, white otherwise. */
export function contrastText(hex: string): string {
  const match = /^#?([0-9a-f]{6})$/i.exec(hex)
  if (!match?.[1]) return '#FFFFFF'
  const value = parseInt(match[1], 16)
  const channel = (shift: number) => {
    const c = ((value >> shift) & 0xff) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  const luminance = 0.2126 * channel(16) + 0.7152 * channel(8) + 0.0722 * channel(0)
  // Contrast with white vs with near-black (#1B2138, L≈0.016).
  const withWhite = 1.05 / (luminance + 0.05)
  const withDark = (luminance + 0.05) / 0.066
  return withWhite >= withDark ? '#FFFFFF' : '#1B2138'
}

export function matchesFilters(item: CalendarItem, filters: CalendarFilters): boolean {
  if (filters.providers.length > 0 && !filters.providers.includes(item.provider)) return false
  if (filters.statuses.length > 0 && !filters.statuses.includes(item.status)) return false
  if (filters.campaignId && item.campaign_id !== filters.campaignId) return false
  const query = filters.search.trim().toLocaleLowerCase()
  if (query) {
    const haystack = `${item.title} ${item.caption_excerpt} ${item.account_name}`.toLocaleLowerCase()
    if (!haystack.includes(query)) return false
  }
  return true
}

/** Event title: post title, else the caption excerpt, prefixed by the account. */
export const eventLabel = (item: CalendarItem, untitled: string): string => item.title.trim() || item.caption_excerpt.trim().split('\n')[0] || untitled

export function eventTitle(item: CalendarItem, untitled: string): string {
  return `${item.account_name} · ${eventLabel(item, untitled)}`
}

export function toCalendarEvents(
  items: readonly CalendarItem[],
  brands: readonly BrandColor[],
  options: { filters?: CalendarFilters; canReschedule: boolean; untitled: string; shortNames?: ReadonlyMap<string, string> },
): CalendarEventInput[] {
  const brandMap = new Map(brands.map((brand) => [brand.id, brand]))
  const filters = options.filters ?? EMPTY_FILTERS
  return items
    .filter((item) => matchesFilters(item, filters))
    .map((item) => {
      const brand = brandMap.get(item.brand_id)
      const color = brand?.color && /^#[0-9a-f]{6}$/i.test(brand.color) ? brand.color : FALLBACK_COLOR
      return {
        id: item.target_id,
        // Brands that share a colour are also named on the event.
        title: `${options.shortNames?.has(item.brand_id) ? `[${options.shortNames.get(item.brand_id)}] ` : ''}${eventTitle(item, options.untitled)}`,
        start: item.at,
        allDay: false as const,
        color,
        contrastColor: contrastText(color),
        editable: options.canReschedule && RESCHEDULABLE_STATUSES.has(item.status),
        className: `ds-event ds-status-${item.status.toLowerCase()}`,
        extendedProps: { item, brandName: brand?.name ?? '', tag: options.shortNames?.has(item.brand_id) ? `[${options.shortNames.get(item.brand_id)}]` : '', label: eventLabel(item, options.untitled) },
      }
    })
}

/** Unique providers/statuses present in the loaded range (filter options). */
export function facetValues(items: readonly CalendarItem[]): { providers: string[]; statuses: string[] } {
  return {
    providers: Array.from(new Set(items.map((item) => item.provider))).sort(),
    statuses: Array.from(new Set(items.map((item) => item.status))).sort(),
  }
}

/** Calendar query range: FullCalendar's visible range clipped to the API's 100-day limit. */
export function clampRange(start: Date, end: Date, maxDays = 100): { from: string; to: string } {
  const maxEnd = new Date(start.getTime() + maxDays * 24 * 3600 * 1000)
  const clipped = end.getTime() > maxEnd.getTime() ? maxEnd : end
  return { from: start.toISOString(), to: clipped.toISOString() }
}
