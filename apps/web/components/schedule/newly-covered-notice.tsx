'use client'

import Link from 'next/link'
import { useEffect, useId, useRef } from 'react'

import { useViewerTimeZone } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { useSocialAccounts } from '@/lib/api/content-hooks'
import type { NewlyCovered } from '@/lib/api/posting-schedule'
import { formatDateTime } from '@/lib/datetime'

type Post = NewlyCovered['posts'][number]

/** The kinds of entry, in the order in which they are listed: each is promised something else. */
const GROUPS = ['coveredScheduled', 'coveredWaiting', 'coveredPlanned', 'coveredPaused'] as const

function groupOf(post: Post): (typeof GROUPS)[number] {
  if (post.state === 'paused') return 'coveredPaused'
  if (post.state === 'awaiting_approval') return 'coveredWaiting'
  return post.series_id ? 'coveredPlanned' : 'coveredScheduled'
}

/** What post_count counts once: a post on all its accounts, or one time of a repeating post. */
const counted = (post: Post) => (post.series_id ? `${post.series_id} ${post.scheduled_at}` : post.post_id)

/**
 * What a blackout or holiday that was just saved has newly covered. The period is already saved and
 * has changed no post, so there is nothing to confirm; it stays until the person closes it.
 */
export function NewlyCoveredNotice({ workspaceId, brandId, covered, onClose }: { workspaceId: string; brandId: string; covered: NewlyCovered; onClose: () => void }) {
  const { dict, t, locale } = useI18n()
  const copy = dict.postingSchedule
  const timeZone = useViewerTimeZone()
  const accounts = useSocialAccounts(workspaceId, brandId)
  const id = useId()
  const box = useRef<HTMLDivElement>(null)
  // The keyboard and the screen reader go to the notice, also when it replaces the one before.
  useEffect(() => box.current?.focus(), [covered])
  // Without the permission to read posts there is no list, only the number.
  const more = covered.posts.length > 0 ? covered.post_count - new Set(covered.posts.map(counted)).size : 0
  return (
    <Alert ref={box} role="region" tabIndex={-1} aria-labelledby={`${id}-title`} aria-describedby={`${id}-hint`} className="outline-none focus-visible:ring-2 focus-visible:ring-ring">
      <AlertTitle id={`${id}-title`} className="line-clamp-none">
        {t(copy.coveredTitle, { count: covered.post_count })}
      </AlertTitle>
      <AlertDescription>
        <p id={`${id}-hint`}>{copy.coveredHint}</p>
        {GROUPS.map((group) => {
          const posts = covered.posts.filter((post) => groupOf(post) === group)
          if (posts.length === 0) return null
          return (
            <div key={group} className="mt-2">
              <p id={`${id}-${group}`}>{copy[group]}</p>
              <ul aria-labelledby={`${id}-${group}`} className="mt-1 grid gap-1 [overflow-wrap:anywhere]">
                {posts.map((post) => {
                  const account = accounts.data?.find((a) => a.id === post.social_account_id)?.display_name
                  return (
                    <li key={`${post.post_id}-${post.social_account_id}-${post.scheduled_at}`} suppressHydrationWarning>
                      <Link href={`/posts/new?post=${encodeURIComponent(post.post_id)}`} className="underline underline-offset-4">
                        <bdi>{post.title || copy.untitled}</bdi>
                      </Link>
                      {account ? (
                        <>
                          {' · '}
                          <bdi>{account}</bdi>
                        </>
                      ) : null}{' '}
                      · {formatDateTime(post.scheduled_at, { locale, timeZone })}
                    </li>
                  )
                })}
              </ul>
            </div>
          )
        })}
        {more > 0 ? <p className="mt-2">{t(copy.coveredMore, { count: more })}</p> : null}
        {covered.posts.some((post) => !post.series_id && post.state !== 'awaiting_approval') ? <p className="mt-2">{copy.coveredEdit}</p> : null}
        {covered.posts.some((post) => post.series_id) ? <p className="mt-2">{copy.coveredRepeat}</p> : null}
        <Button type="button" variant="outline" size="sm" className="mt-2" onClick={onClose}>
          {dict.common.close}
        </Button>
      </AlertDescription>
    </Alert>
  )
}
