// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, createElement, type ComponentProps, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { I18nProvider } from '@/components/providers/i18n-provider'
import { AccountRulesDialog } from '@/components/schedule/account-rules-dialog'
import { PostingScheduleSection } from '@/components/schedule/posting-schedule-section'
import { TooltipProvider } from '@/components/ui/tooltip'
import { contentKeys } from '@/lib/api/content-keys'
import { postingScheduleKey, type PostingSchedule } from '@/lib/api/posting-schedule'
import { formatDateTime } from '@/lib/datetime'

import { enDict } from './dicts'

vi.mock('next/navigation', () => ({ useRouter: () => ({ refresh: () => undefined, replace: () => undefined, push: () => undefined }) }))

const AT = '2027-03-05T03:00:00Z'
const rules = { min_interval_minutes: 60, daily_post_limit: 0, reels_min_lead_minutes: 45, duplicate_window_days: 30, block_expired_content: true, blackouts: [], holidays: [] as string[] }
const schedule: PostingSchedule = { affected: { count: 0, posts: [] }, timezone: 'Asia/Bangkok', brand: { ...rules, holidays: ['2027-03-05'] }, accounts: [], slots: [] }
const covered = { count: 23, post_count: 23, posts: [{ post_id: 'p1', social_account_id: 'a1', title: 'Weekly tip', scheduled_at: AT }] }
const nothing = { count: 0, post_count: 0, posts: [] }

let root: Root
let answers: PostingSchedule[]

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  vi.stubGlobal('fetch', async () => new Response(JSON.stringify({ data: answers.shift() }), { status: 200 }))
  answers = []
  root = createRoot(document.body.appendChild(document.createElement('div')))
})

afterEach(async () => {
  await act(async () => root.unmount())
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

async function render(node: ReactNode) {
  const client = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity, retry: false } } })
  client.setQueryData(postingScheduleKey('w', 'b'), schedule)
  client.setQueryData(contentKeys.socialAccounts('w', 'b'), [{ id: 'a1', display_name: 'Shop page' }])
  const i18n = createElement(I18nProvider, { initialLocale: 'en', initialDict: enDict } as ComponentProps<typeof I18nProvider>, createElement(TooltipProvider, null, node))
  await act(async () => root.render(createElement(QueryClientProvider, { client } as ComponentProps<typeof QueryClientProvider>, i18n)))
}

async function press(name: string) {
  const button = [...document.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === name)
  if (!button) throw new Error(`no button "${name}"`)
  await act(async () => button.click())
  await act(async () => new Promise((resolve) => setTimeout(resolve, 20)))
}

/** The notice is a region that is named by its heading, so that a screen reader can find it. */
const notice = () => document.querySelector<HTMLElement>('[role="region"][aria-labelledby]')

const section = createElement(PostingScheduleSection, { workspaceId: 'w', brandId: 'b', canManage: true })

/** Takes the holiday away, or back, and saves the periods. */
async function save(next: Partial<PostingSchedule>) {
  answers.push({ ...schedule, ...next })
  const remove = [...document.querySelectorAll('button')].find((b) => b.getAttribute('aria-label')?.includes('2027') || b.getAttribute('aria-label')?.includes('Mar'))
  if (!remove) throw new Error('no holiday to remove')
  await act(async () => remove.click())
  await press(enDict.postingSchedule.savePeriods)
}

describe('what a saved period newly covers', () => {
  it('is told on the brand page until the person closes it', async () => {
    await render(section)
    await save({ newly_affected: covered })
    const box = notice()
    expect(box?.textContent).toContain('23 posts are inside the period you just set')
    expect(box?.textContent).toContain(enDict.postingSchedule.coveredHint)
    expect(box?.textContent).toContain('Shop page')
    expect(box?.textContent).toContain(formatDateTime(AT, { locale: 'en', timeZone: 'Asia/Bangkok' }))
    expect(box?.textContent).toContain('and 22 more')
    expect(box?.querySelector('a')?.getAttribute('href')).toBe('/posts/new?post=p1')
    expect(document.activeElement).toBe(box)
    await press(enDict.common.close)
    expect(notice()).toBeNull()
    // The keyboard stays where the periods were saved.
    expect(document.activeElement?.textContent).toContain(enDict.postingSchedule.savePeriods)
  })

  it('promises of each kind of entry only what is true of it', async () => {
    await render(section)
    const entry = { social_account_id: 'a1', scheduled_at: AT }
    await save({
      newly_affected: {
        count: 4,
        post_count: 4,
        posts: [
          { ...entry, post_id: 'p1', title: 'Single' },
          { ...entry, post_id: 'p2', title: 'Copy', state: 'awaiting_approval' },
          { ...entry, post_id: 'p3', title: 'Source', series_id: 's1' },
          { ...entry, post_id: 'p4', title: 'Held', state: 'paused' },
        ],
      },
    })
    const copy = enDict.postingSchedule
    const listed = [...(notice()?.querySelectorAll('ul') ?? [])].map((list) => [
      document.getElementById(list.getAttribute('aria-labelledby') ?? '')?.textContent,
      [...list.querySelectorAll('a')].map((a) => a.textContent),
    ])
    expect(listed).toEqual([
      [copy.coveredScheduled, ['Single']],
      [copy.coveredWaiting, ['Copy']],
      [copy.coveredPlanned, ['Source']],
      [copy.coveredPaused, ['Held']],
    ])
    expect(notice()?.textContent).toContain(copy.coveredEdit)
    expect(notice()?.textContent).toContain(copy.coveredRepeat)
  })

  it('says nothing of editing or of repeating posts when no entry calls for it', async () => {
    await render(section)
    await save({ newly_affected: { count: 1, post_count: 1, posts: [{ post_id: 'p2', social_account_id: 'a1', title: 'Copy', scheduled_at: AT, state: 'awaiting_approval' }] } })
    expect(notice()?.textContent).not.toContain(enDict.postingSchedule.coveredScheduled)
    expect(notice()?.textContent).not.toContain(enDict.postingSchedule.coveredEdit)
    expect(notice()?.textContent).not.toContain(enDict.postingSchedule.coveredRepeat)
  })

  it('counts a post once however many accounts it goes out on', async () => {
    await render(section)
    const posts = ['a1', 'a2', 'a3'].map((social_account_id) => ({ post_id: 'p1', social_account_id, title: 'Weekly tip', scheduled_at: AT }))
    await save({ newly_affected: { count: 3, post_count: 1, posts } })
    expect(notice()?.textContent).toContain('1 post is inside the period you just set')
    expect(notice()?.querySelectorAll('li')).toHaveLength(3)
    expect(notice()?.textContent).not.toContain('more')
  })

  it('says how many posts and planned times are left out of a cut list', async () => {
    await render(section)
    const later = '2027-03-12T03:00:00Z'
    const posts = [
      { post_id: 'p1', social_account_id: 'a1', title: 'Single', scheduled_at: AT },
      { post_id: 'p1', social_account_id: 'a2', title: 'Single', scheduled_at: AT },
      { post_id: 'p3', social_account_id: 'a1', title: 'Source', scheduled_at: AT, series_id: 's1' },
      { post_id: 'p3', social_account_id: 'a2', title: 'Source', scheduled_at: AT, series_id: 's1' },
      { post_id: 'p3', social_account_id: 'a1', title: 'Source', scheduled_at: later, series_id: 's1' },
    ]
    await save({ newly_affected: { count: 9, post_count: 5, posts } })
    expect(notice()?.textContent).toContain('5 posts are inside')
    expect(notice()?.textContent).toContain('and 2 more')
  })

  it('is not shown when nothing is newly covered', async () => {
    await render(section)
    await save({ brand: rules, newly_affected: nothing })
    expect(notice()).toBeNull()
  })

  it('gives only the number to a person who may not read posts', async () => {
    await render(section)
    await save({ newly_affected: { count: 2, post_count: 2, posts: [] } })
    expect(notice()?.textContent).toContain('2 posts are inside the period you just set')
    expect(notice()?.textContent).not.toContain('more')
    expect(notice()?.querySelector('li')).toBeNull()
  })

  it('keeps the dialog of one account open to say it, and closes it when nothing is covered', async () => {
    const closed = vi.fn()
    const dialog = createElement(AccountRulesDialog, { open: true, onOpenChange: closed, workspaceId: 'w', brandId: 'b', accountId: 'a1', accountName: 'Shop page' })
    await render(dialog)
    answers.push({ ...schedule, newly_affected: covered })
    await press(enDict.postingSchedule.saveAccount)
    expect(notice()?.textContent).toContain('Weekly tip')
    expect(document.activeElement).toBe(notice())
    expect(closed).not.toHaveBeenCalled()
    await press(enDict.common.close)
    expect(closed).toHaveBeenCalledWith(false)

    closed.mockClear()
    await act(async () => root.render(null))
    await render(dialog)
    answers.push({ ...schedule, newly_affected: nothing })
    await press(enDict.postingSchedule.saveAccount)
    expect(notice()).toBeNull()
    expect(closed).toHaveBeenCalledWith(false)
  })
})
