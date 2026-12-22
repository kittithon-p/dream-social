'use client'

import { useMutation } from '@tanstack/react-query'
import { ExternalLink, FileText as FileTextIcon, Pencil, RotateCw } from 'lucide-react'
import Link from 'next/link'
import { useMemo, useState } from 'react'
import { toast } from 'sonner'

import { IconButton, IconLink } from '@/components/common/icon-button'
import { PlatformIcon } from '@/components/common/platform-icon'
import { statusReasonText } from '@/lib/i18n/server-text'
import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useCalendar, usePosts } from '@/lib/api/content-hooks'
import { contentApi } from '@/lib/api/content-endpoints'
import type { PostListItem } from '@/lib/api/content-schemas'
import { providerLabel } from '@/lib/composer/capabilities'
import { errorMessage } from '@/lib/errors'
import { useDebouncedValue } from '@/lib/hooks/use-debounced-value'

import { PostDetailSheet } from './post-detail-sheet'
import { useInvalidateContent } from './use-content-invalidate'
import { EDITABLE_STATUSES, postLabel } from './post-labels'
import { LIST_STATUSES, publishedLinks, RETRYABLE_POST_STATUSES, type PostListVariant, type PublishedLink } from '@/lib/pages/post-list'
import { BrandDot, ProviderMark, StatusBadge } from './status-badge'

export function PostListView({ variant }: { variant: PostListVariant }) {
  const { can } = useApp()
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  return <PostList variant={variant} />
}

function PostList({ variant }: { variant: PostListVariant }) {
  const { dict } = useI18n()
  const { workspaceId, selectedBrand, can } = useApp()
  const copy = dict.postList[variant]
  const [filter, setFilter] = useState('all')
  const [search, setSearch] = useState('')
  const q = useDebouncedValue(search.trim(), 300)
  const [openPost, setOpenPost] = useState<string | null>(null)
  const status = filter === 'all' ? LIST_STATUSES[variant].join(',') : filter
  const list = usePosts(workspaceId, { brand_id: selectedBrand?.id, status, q: q || undefined })
  const posts = useMemo(() => list.data?.pages.flatMap((page) => page.data) ?? [], [list.data])

  // One calendar request (last 100 days) supplies the public links of published rows.
  const [range] = useState(() => {
    const now = Date.now()
    return { from: new Date(now - 99 * 86_400_000).toISOString(), to: new Date(now + 86_400_000).toISOString() }
  })
  const calendar = useCalendar(workspaceId, variant === 'published' ? { ...range, brand_id: selectedBrand?.id } : null)
  const links = useMemo(() => publishedLinks(calendar.data ?? []), [calendar.data])

  const filters = variant === 'drafts' ? (['all', 'DRAFT', 'REJECTED', 'PENDING_REVIEW', 'APPROVED'] as const) : null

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
                {dict.postList.drafts.filters[value]}
              </Button>
            ))}
          </div>
        ) : null}
      </div>

      {list.isPending ? (
        <LoadingState rows={5} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => void list.refetch()} />
      ) : posts.length === 0 ? (
        <EmptyState
          // A filtered or searched list that is empty is a small thing: the picture is for the list itself.
          art={q || filter !== 'all' ? undefined : variant === 'drafts' ? 'drafts' : variant === 'failed' ? 'nothing-failed' : 'first-post'}
          icon={FileTextIcon}
          title={copy.emptyTitle}
          description={copy.emptyBody}
        />
      ) : (
        <>
          <ul className="divide-y divide-border rounded-lg border border-border bg-card">
            {posts.map((post) => (
              <PostRow key={post.id} post={post} variant={variant} links={links.get(post.id) ?? []} onOpen={() => setOpenPost(post.id)} />
            ))}
          </ul>
          {list.hasNextPage ? (
            <Button type="button" variant="outline" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
              {list.isFetchingNextPage ? dict.common.loading : dict.common.loadMore}
            </Button>
          ) : null}
        </>
      )}
      <PostDetailSheet postId={openPost} onOpenChange={(open) => (open ? undefined : setOpenPost(null))} />
    </div>
  )
}

function PostRow({ post, variant, links, onOpen }: { post: PostListItem; variant: PostListVariant; links: PublishedLink[]; onOpen: () => void }) {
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
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 text-sm">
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
          {post.providers.length > 0 ? (
            <span role="group" aria-label={post.providers.map(providerLabel).join(', ')} className="flex items-center gap-1.5">
              {post.providers.map((provider) => (
                <span key={provider} title={providerLabel(provider)} className="flex">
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
