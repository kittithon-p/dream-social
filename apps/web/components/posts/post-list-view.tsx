'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, ExternalLink, FileText as FileTextIcon, ListPlus, Pencil, RotateCw } from 'lucide-react'
import Link from 'next/link'
import { useCallback, useMemo, useState } from 'react'
import { toast } from 'sonner'

import { IconButton, IconLink } from '@/components/common/icon-button'
import { PlatformIcon } from '@/components/common/platform-icon'
import { Kept, WaitingText } from '@/components/common/waiting'
import { statusReasonText } from '@/lib/i18n/server-text'
import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { SeriesMark } from '@/components/series/series-mark'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { postPreviewQuery, useCalendar, usePosts } from '@/lib/api/content-hooks'
import { BULK_LIMIT, bulkApi, RELEASE_LIMIT, type BulkResult } from '@/lib/api/bulk'
import { contentApi } from '@/lib/api/content-endpoints'
import type { PostDetail, PostListItem } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { providerLabel } from '@/lib/composer/capabilities'
import { errorMessage } from '@/lib/errors'
import { useAnswered } from '@/lib/hooks/use-answered'
import { useDebouncedValue } from '@/lib/hooks/use-debounced-value'
import { rowReviewNote } from '@/lib/pages/post-review'

import { TermsFor } from '../composer/account-settings'
import { BulkFailures, useBulkOutcome } from './bulk-results'
import { PostDetailSheet } from './post-detail-sheet'
import { useInvalidateContent } from './use-content-invalidate'
import { EDITABLE_STATUSES, postLabel } from './post-labels'
import { LIST_STATUSES, publishedLinks, RETRYABLE_POST_STATUSES, type PostListVariant, type PublishedLink } from '@/lib/pages/post-list'
import { ReleaseDrafts } from './release-drafts'
import { BrandDot, ProviderMark, StatusBadge } from './status-badge'

interface Plan {
  /** Where the posts are: the answer may come after another workspace was chosen. */
  workspaceId: string
  mode: 'queue' | 'next_slot'
  drafts: PostDetail[]
  /** Post → the version that may go out. */
  versions: Map<string, string>
}

export function PostListView({ variant }: { variant: PostListVariant }) {
  const { can } = useApp()
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  return <PostList variant={variant} />
}

function PostList({ variant }: { variant: PostListVariant }) {
  const { dict, t } = useI18n()
  const { workspaceId, brands, selectedBrand, can } = useApp()
  const copy = dict.postList[variant]
  const [filter, setFilter] = useState('all')
  const [search, setSearch] = useState('')
  const q = useDebouncedValue(search.trim(), 300)
  const [openPost, setOpenPost] = useState<string | null>(null)
  const status = filter === 'all' ? LIST_STATUSES[variant].join(',') : filter
  const list = usePosts(workspaceId, { brand_id: selectedBrand?.id, status, q: q || undefined }, true, { keep: true })
  // The rows on screen are still those of the previous filter: nothing may be done with them as a group.
  const stale = list.isPlaceholderData
  const filtered = useAnswered(Boolean(q) || filter !== 'all', stale)
  // A kept list says nothing about further pages of its own.
  const more = useAnswered(list.hasNextPage, stale)
  const posts = useMemo(() => list.data?.pages.flatMap((page) => page.data) ?? [], [list.data])
  // Post → the version that was in the list when it was ticked: a text saved since then has not been seen.
  const [selected, setSelected] = useState<ReadonlyMap<string, string>>(new Map())
  const [failures, setFailures] = useState<BulkResult[]>([])
  const outcome = useBulkOutcome()
  const invalidate = useInvalidateContent()
  // An approved post can go onto the schedule from here, and a draft of somebody who needs no approval. An archived brand takes nothing new.
  const mayPublish = can('posts.publish')
  const archived = useMemo(() => new Set(brands.filter((brand) => brand.status !== 'active').map((brand) => brand.id)), [brands])
  const plannable = useCallback((post: PostListItem) => (post.status === 'APPROVED' || (mayPublish && post.status === 'DRAFT')) && !archived.has(post.brand_id), [mayPublish, archived])
  // Posts that left the list, or were scheduled meanwhile, must not stay chosen.
  const chosen = useMemo(() => posts.filter((post) => selected.has(post.id) && plannable(post)), [posts, selected, plannable])
  const limit = chosen.some((post) => post.status !== 'APPROVED') ? RELEASE_LIMIT : BULK_LIMIT
  const titleOf = (postId: string) => {
    const found = posts.find((post) => post.id === postId)
    return found ? postLabel(found, dict.postList.untitled) : dict.postList.untitled
  }
  const toggle = (post: PostListItem) =>
    setSelected((current) => {
      const next = new Map(current)
      if (!next.delete(post.id)) next.set(post.id, post.current_version_id ?? '')
      return next
    })
  const queryClient = useQueryClient()
  // What is about to be planned, with the drafts as they were read for the question: those versions go out, no later ones.
  const [plan, setPlan] = useState<Plan | null>(null)
  const prepare = useMutation({
    mutationFn: async (mode: Plan['mode']): Promise<Plan> => {
      const picked = chosen.slice(0, limit)
      const drafts = await Promise.all(
        picked
          .filter((post) => post.status !== 'APPROVED')
          .map(async ({ id }) => {
            const detail = await contentApi.posts.get(workspaceId, id)
            await queryClient.fetchQuery(postPreviewQuery(workspaceId, id, detail.version.id))
            return detail
          }),
      )
      const versions = new Map(picked.map((post) => [post.id, selected.get(post.id) ?? '']))
      for (const { post, version } of drafts) versions.set(post.id, version.id)
      return { workspaceId, mode, drafts, versions }
    },
    onSuccess: (next) => (next.drafts.length > 0 ? setPlan(next) : schedule.mutate(next)),
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const schedule = useMutation({
    mutationFn: ({ workspaceId, mode, versions }: Plan) => bulkApi.schedule(workspaceId, [...versions.keys()], mode, Object.fromEntries([...versions].filter(([, version]) => version))),
    onSuccess: async ({ results }) => {
      setPlan(null)
      setSelected(new Map())
      outcome(results, setFailures)
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  const planning = prepare.isPending || schedule.isPending

  // One calendar request (last 100 days) supplies the public links of published rows.
  const [range] = useState(() => {
    const now = Date.now()
    return { from: new Date(now - 99 * 86_400_000).toISOString(), to: new Date(now + 86_400_000).toISOString() }
  })
  const calendar = useCalendar(workspaceId, variant === 'published' ? { ...range, brand_id: selectedBrand?.id } : null)
  const links = useMemo(() => publishedLinks(calendar.data ?? []), [calendar.data])

  const filters = variant === 'drafts' ? ['all', ...LIST_STATUSES.drafts] : null
  const filterLabels: Record<string, string | undefined> = dict.postList.drafts.filters

  return (
    <div className="space-y-6">
      <PageHeader
        title={copy.title}
        description={copy.subtitle}
        actions={
          variant === 'drafts' && can('posts.draft') ? (
            <Link href="/posts/new" className={buttonVariants({ size: 'sm' })}>
              {dict.nav.items.createPost}
            </Link>
          ) : undefined
        }
      />
      <div className="flex flex-wrap items-center gap-3">
        <Input type="search" className="max-w-xs" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={dict.postList.search} aria-label={dict.postList.search} />
        {filters ? (
          <div className="flex flex-wrap gap-1" role="group" aria-label={dict.postList.columns.status}>
            {filters.map((value) => (
              <Button key={value} type="button" size="sm" variant={filter === value ? 'default' : 'outline'} aria-pressed={filter === value} onClick={() => setFilter(value)}>
                {filterLabels[value] ?? (dict.statuses as Record<string, string>)[value]}
              </Button>
            ))}
          </div>
        ) : null}
      </div>

      {chosen.length > 0 ? (
        <div role="region" aria-label={t(dict.bulk.selected, { count: chosen.length })} className="sticky top-(--below-bar) z-10 flex flex-wrap items-center gap-2 rounded-md border border-primary/40 bg-card px-3 py-2 text-sm">
          <span className="me-auto font-medium">{t(dict.bulk.selected, { count: chosen.length })}</span>
          {chosen.length > limit ? <span className="text-xs text-muted-foreground">{t(dict.bulk.limit, { max: limit })}</span> : null}
          <Button type="button" size="sm" variant="ghost" onClick={() => setSelected(new Map())}>
            {dict.bulk.clear}
          </Button>
          <Button type="button" size="sm" variant="outline" disabled={planning || stale} onClick={() => prepare.mutate('next_slot')}>
            <CalendarClock aria-hidden />
            {dict.bulk.nextSlot}
          </Button>
          <Button type="button" size="sm" disabled={planning || stale} onClick={() => prepare.mutate('queue')}>
            <ListPlus aria-hidden />
            {dict.bulk.addToQueue}
          </Button>
          <p className="w-full text-xs text-muted-foreground">{dict.bulk.scheduleHelp}</p>
          {/* The list does not know which posts are branded content, so the terms name both. */}
          {chosen.some((post) => post.providers.includes('tiktok')) ? <TermsFor targets={[{ provider: 'tiktok', options: { brand_content: true } }]} /> : null}
        </div>
      ) : null}

      <Kept busy={stale} className="space-y-6">
      {list.isPending ? (
        <LoadingState rows={5} />
      ) : unreadable(list) ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : posts.length === 0 ? (
        <EmptyState
          // A filtered or searched list that is empty is a small thing: the picture is for the list itself.
          art={filtered ? undefined : variant === 'drafts' ? 'drafts' : variant === 'failed' ? 'nothing-failed' : 'first-post'}
          icon={FileTextIcon}
          title={copy.emptyTitle}
          description={copy.emptyBody}
        />
      ) : (
        <>
          <ul className="divide-y divide-border rounded-lg border border-border bg-card">
            {posts.map((post) => (
              <PostRow
                key={post.id}
                post={post}
                variant={variant}
                links={links.get(post.id) ?? []}
                onOpen={() => setOpenPost(post.id)}
                checked={selected.has(post.id)}
                onCheck={variant === 'drafts' && can('posts.schedule') && plannable(post) ? () => toggle(post) : undefined}
                checkLocked={stale}
              />
            ))}
          </ul>
          {more ? (
            <Button type="button" variant="outline" disabled={list.isFetchingNextPage || stale} onClick={() => void list.fetchNextPage()}>
              <WaitingText pending={list.isFetchingNextPage} label={dict.common.loading}>{dict.common.loadMore}</WaitingText>
            </Button>
          ) : null}
        </>
      )}
      </Kept>
      <PostDetailSheet postId={openPost} onOpenChange={(open) => (open ? undefined : setOpenPost(null))} />
      <ReleaseDrafts drafts={plan?.workspaceId === workspaceId ? plan.drafts : []} withApproved={plan !== null && plan.versions.size > plan.drafts.length} confirmLabel={plan?.mode === 'next_slot' ? dict.bulk.nextSlot : dict.bulk.addToQueue} pending={schedule.isPending} onConfirm={() => plan && schedule.mutate(plan)} onClose={() => setPlan(null)} />
      <BulkFailures rows={failures} label={titleOf} onClose={() => setFailures([])} />
    </div>
  )
}

function PostRow({ post, variant, links, onOpen, checked, onCheck, checkLocked }: { post: PostListItem; variant: PostListVariant; links: PublishedLink[]; onOpen: () => void; checked: boolean; onCheck?: () => void; checkLocked: boolean }) {
  const { dict, t } = useI18n()
  const { brands, can, workspaceId } = useApp()
  const invalidate = useInvalidateContent()
  const retry = useMutation({
    mutationFn: () => contentApi.posts.retryFailed(workspaceId, post.id),
    onSuccess: async (result) => {
      const checking = result.checking_targets > 0 ? t(dict.postDetail.checking, { count: result.checking_targets }) : undefined
      toast.success(t(dict.postDetail.retried, { count: result.retried_targets }), { description: checking, duration: checking ? 10_000 : undefined })
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const brand = brands.find((entry) => entry.id === post.brand_id)
  const kinds = dict.contentKinds as Record<string, string>
  const label = postLabel(post, dict.postList.untitled)
  const editable = variant === 'drafts' && can('posts.draft') && EDITABLE_STATUSES.has(post.status)
  const retryable = can('posts.publish') && RETRYABLE_POST_STATUSES.has(post.status)
  const note = variant === 'drafts' ? rowReviewNote(post) : null
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 text-sm">
      {onCheck ? <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={checked} disabled={checkLocked} onChange={onCheck} aria-label={t(dict.bulk.select, { title: label })} /> : null}
      <div className="min-w-0 flex-1 basis-64 space-y-1">
        <button type="button" onClick={onOpen} className="block max-w-full truncate text-start font-medium hover:underline">
          {label}
        </button>
        <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          {brand ? (
            <span className="flex items-center gap-1.5">
              <BrandDot color={brand.color} />
              <bdi>{brand.name}</bdi>
            </span>
          ) : null}
          <span>{kinds[post.content_kind] ?? post.content_kind}</span>
          {post.series_id ? <SeriesMark seriesId={post.series_id} /> : null}
          {post.providers.length > 0 ? (
            <span role="group" aria-label={post.providers.map((p) => providerLabel(p, dict)).join(', ')} className="flex items-center gap-1.5">
              {post.providers.map((provider) => (
                <span key={provider} title={providerLabel(provider, dict)} className="flex">
                  <PlatformIcon provider={provider} className="size-3.5" />
                </span>
              ))}
            </span>
          ) : null}
          {variant === 'published' ? (
            <span>
              {dict.postList.published.firstPublished} <Time value={post.first_published_at} />
            </span>
          ) : (
            <Time value={post.updated_at} />
          )}
        </p>
        {variant === 'failed' && statusReasonText(post, dict) ? (
          <p className="text-xs text-destructive">
            {dict.postList.failed.reason}: {statusReasonText(post, dict)}
          </p>
        ) : null}
        {variant === 'drafts' && brand && brand.status !== 'active' ? <p className="text-xs text-warning-subtle-foreground">{dict.statusReasons.brand_inactive}</p> : null}
        {note ? (
          <p className="line-clamp-2 text-xs break-words text-destructive">
            {note.decision === 'rejected' ? dict.approvalsPage.rejected : dict.approvalsPage.changesRequested}: {note.comment}
          </p>
        ) : null}
        {links.length > 0 ? (
          <ul className="flex flex-wrap gap-3" aria-label={dict.postList.published.links}>
            {links.map((link) => (
              <li key={link.url}>
                <a href={link.url} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 text-xs text-primary hover:underline">
                  <ProviderMark provider={link.provider} />
                  {link.account}
                  <ExternalLink className="size-3" aria-hidden />
                </a>
              </li>
            ))}
          </ul>
        ) : null}
      </div>
      <StatusBadge status={post.status} />
      {retryable ? <IconButton label={`${dict.postDetail.actions.retryFailed} ${label}`} icon={RotateCw} pending={retry.isPending} onClick={() => retry.mutate()} /> : null}
      {editable ? (
        <IconLink href={`/posts/new?post=${encodeURIComponent(post.id)}`} label={`${dict.postList.edit} ${label}`} icon={Pencil} />
      ) : null}
    </li>
  )
}
