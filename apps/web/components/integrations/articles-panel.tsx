'use client'

import { useAnswered } from '@/lib/hooks/use-answered'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ExternalLink, Newspaper as NewspaperIcon, Plus } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { Kept, Waiting, WaitingText } from '@/components/common/waiting'
import { ToneBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { keepInWorkspace } from '@/lib/api/content-hooks'
import { integrationsApi, type Article } from '@/lib/api/integrations'
import { unreadable } from '@/lib/api/query-state'
import { articlesQuery } from '@/lib/api/queries'
import { isHttpUrl } from '@/lib/composer/render'
import { errorMessage } from '@/lib/errors'
import { isWebLink } from '@/lib/pages/integrations'
import { storePrefill } from '@/lib/pages/prefill'

import { CancelArticlePosts } from './cancel-article-posts'

const STATUSES = ['published', 'unpublished', 'deleted'] as const

export function ArticlesPanel() {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand, can } = useApp()
  const copy = dict.integrationsPage
  const [status, setStatus] = useState('')
  const [importing, setImporting] = useState(false)
  const [openId, setOpenId] = useState<string | null>(null)
  const params = { brand_id: selectedBrand?.id, status }
  const query = useInfiniteQuery({ ...articlesQuery(workspaceId, params), placeholderData: keepInWorkspace(workspaceId) })
  const more = useAnswered(query.hasNextPage, query.isPlaceholderData)
  const articles = query.data?.pages.flatMap((page) => page.data) ?? []
  const labels = copy.articleStatuses as Record<string, string>

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        {can('posts.draft') && brands.length > 0 ? (
          <Button type="button" size="sm" onClick={() => setImporting(true)}>
            <Plus aria-hidden />
            {copy.import}
          </Button>
        ) : null}
        <NativeSelect aria-label={copy.articleStatus} value={status} onChange={(event) => setStatus(event.target.value)}>
          <NativeSelectOption value="">{copy.allStatuses}</NativeSelectOption>
          {STATUSES.map((value) => (
            <NativeSelectOption key={value} value={value}>
              {labels[value]}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      {query.isPending ? (
        <LoadingState rows={4} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : articles.length === 0 ? (
        <Kept busy={query.isPlaceholderData}>
          <EmptyState icon={NewspaperIcon} title={copy.noArticlesTitle} description={copy.noArticlesBody} />
        </Kept>
      ) : (
        <Kept busy={query.isPlaceholderData}>
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {articles.map((article) => (
            <li key={article.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 text-sm">
              <div className="min-w-0 flex-1 basis-56">
                <button type="button" onClick={() => setOpenId(article.id)} className="block max-w-full truncate text-start font-medium hover:underline">
                  <bdi>{article.title || article.url}</bdi>
                </button>
                <p className="text-xs text-muted-foreground">
                  <Time value={article.published_at ?? article.updated_at} />
                </p>
              </div>
              <ToneBadge tone={article.status === 'published' ? 'success' : 'muted'} status={article.status}>{labels[article.status] ?? article.status}</ToneBadge>
            </li>
          ))}
        </ul>
        </Kept>
      )}
      {more ? (
        <Button type="button" variant="outline" disabled={query.isFetchingNextPage || query.isPlaceholderData} onClick={() => void query.fetchNextPage()}>
          <WaitingText pending={query.isFetchingNextPage} label={dict.common.loadingMore}>{dict.common.loadMore}</WaitingText>
        </Button>
      ) : null}
      <Dialog open={importing} onOpenChange={setImporting}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{copy.import}</DialogTitle>
            <DialogDescription>{copy.importHint}</DialogDescription>
          </DialogHeader>
          {importing ? <ImportForm onDone={() => setImporting(false)} /> : null}
        </DialogContent>
      </Dialog>
      <ArticleDialog articleId={openId} onClose={() => setOpenId(null)} />
    </div>
  )
}

function ImportForm({ onDone }: { onDone: () => void }) {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand } = useApp()
  const queryClient = useQueryClient()
  const copy = dict.integrationsPage
  const [brandId, setBrandId] = useState(selectedBrand?.id ?? brands[0]?.id ?? '')
  const [url, setUrl] = useState('')
  const [error, setError] = useState<string>()
  const run = useMutation({
    mutationFn: () => integrationsApi.importArticle(workspaceId, { brand_id: brandId, url: url.trim() }),
    onSuccess: async () => {
      toast.success(copy.imported)
      await queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'articles'] })
      onDone()
    },
  })
  return (
    <form
      method="post"
      noValidate
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (!isHttpUrl(url.trim())) {
          setError(dict.composer.validation.linkInvalid)
          return
        }
        setError(undefined)
        run.mutate()
      }}
    >
      <FormError message={run.isError ? errorMessage(run.error, dict) : null} />
      <Field label={copy.brand} required>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={brandId} onChange={(event) => setBrandId(event.target.value)}>
            {brands.map((brand) => (
              <NativeSelectOption key={brand.id} value={brand.id}>
                {brand.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <Field label={copy.articleUrl} error={error} required>
        {(control) => <Input {...control} type="url" placeholder="https://example.com/news/article" value={url} onChange={(event) => setUrl(event.target.value)} />}
      </Field>
      <Button type="submit" disabled={run.isPending} aria-busy={run.isPending} className="justify-self-end">
        <Waiting pending={run.isPending}>{copy.importAction}</Waiting>
      </Button>
    </form>
  )
}

function ArticleDialog({ articleId, onClose }: { articleId: string | null; onClose: () => void }) {
  const { dict } = useI18n()
  return (
    <Dialog open={articleId !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{dict.integrationsPage.article}</DialogTitle>
          <DialogDescription className="sr-only">{dict.integrationsPage.article}</DialogDescription>
        </DialogHeader>
        {articleId ? <ArticleBody articleId={articleId} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function ArticleBody({ articleId }: { articleId: string }) {
  const { workspaceId } = useApp()
  const query = useQuery({ queryKey: ['workspaces', workspaceId, 'articles', 'detail', articleId], queryFn: () => integrationsApi.article(workspaceId, articleId) })
  if (query.isPending) return <LoadingState rows={4} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  return <ArticleContent article={query.data} />
}

function ArticleContent({ article }: { article: Article }) {
  const { dict } = useI18n()
  const { can } = useApp()
  const router = useRouter()
  const copy = dict.integrationsPage
  return (
    <div className="space-y-3 text-sm">
      <h3 dir="auto" className="font-semibold break-words">{article.title || article.url}</h3>
      {article.excerpt ? <p className="text-muted-foreground">{article.excerpt}</p> : null}
      {article.body_text ? <p className="max-h-60 overflow-y-auto rounded-md border border-border bg-muted/40 p-3 whitespace-pre-wrap">{article.body_text}</p> : null}
      <CancelArticlePosts articleId={article.id} />
      <div className="flex flex-wrap gap-2">
        {isWebLink(article.url) ? (
          <a href={article.url} target="_blank" rel="noopener noreferrer" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
            <ExternalLink aria-hidden />
            {copy.openOriginal}
          </a>
        ) : null}
        {can('posts.draft') && article.status === 'published' ? (
          <Button
            type="button"
            size="sm"
            onClick={() => {
              storePrefill({ brandId: article.brand_id, caption: article.title, linkUrl: isWebLink(article.url) ? article.url : '' })
              router.push(`/posts/new?n=${article.id.slice(0, 8)}`)
            }}
          >
            {copy.writePost}
          </Button>
        ) : null}
      </div>
      {can('posts.draft') && article.status === 'published' ? <p className="text-xs text-muted-foreground">{copy.notLinked}</p> : null}
    </div>
  )
}
