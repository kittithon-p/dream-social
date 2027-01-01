'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, FileText as FileTextIcon, Megaphone as MegaphoneIcon, Pencil, Plus, Trash2 } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Kept } from '@/components/common/waiting'
import { PageHeader } from '@/components/common/page-header'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { PostDetailSheet } from '@/components/posts/post-detail-sheet'
import { postLabel } from '@/components/posts/post-labels'
import { BrandDot, StatusBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { contentApi } from '@/lib/api/content-endpoints'
import { useCampaigns, usePosts } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import type { Campaign } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { formatPlainDate } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { storePrefill } from '@/lib/pages/prefill'

import { TemplatesPanel } from '@/components/templates/templates-panel'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { campaignsQuery, templatesQuery } from '@/lib/api/queries'
import { onReach } from '@/lib/reach'

import { CampaignForm } from './campaign-form'

export function CampaignsView() {
  const { can } = useApp()
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  return <CampaignsAndTemplates />
}

function CampaignsAndTemplates() {
  const { dict } = useI18n()
  const { workspaceId, selectedBrand } = useApp()
  const queryClient = useQueryClient()
  return (
    <Tabs defaultValue="campaigns">
      <TabsList>
        <TabsTrigger value="campaigns" {...onReach(() => queryClient.prefetchQuery(campaignsQuery(workspaceId, selectedBrand?.id)))}>
          {dict.campaigns.title}
        </TabsTrigger>
        <TabsTrigger value="templates" {...onReach(() => queryClient.prefetchQuery(templatesQuery(workspaceId, selectedBrand?.id)))}>
          {dict.templates.title}
        </TabsTrigger>
      </TabsList>
      <TabsContent value="campaigns" className="pt-4">
        <Campaigns />
      </TabsContent>
      <TabsContent value="templates" className="pt-4">
        <TemplatesPanel />
      </TabsContent>
    </Tabs>
  )
}

function Campaigns() {
  const { dict, t, locale } = useI18n()
  const { workspaceId, brands, selectedBrand, can } = useApp()
  const canManage = can('campaigns.manage')
  const queryClient = useQueryClient()
  const query = useCampaigns(workspaceId, selectedBrand?.id, true, { keep: true })
  const [editing, setEditing] = useState<Campaign | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Campaign | null>(null)
  const [viewing, setViewing] = useState<Campaign | null>(null)

  const remove = useMutation({
    mutationFn: (campaignId: string) => contentApi.campaigns.remove(workspaceId, campaignId),
    onSuccess: async () => {
      toast.success(dict.campaigns.deleted)
      setDeleting(null)
      await queryClient.invalidateQueries({ queryKey: contentKeys.campaignsRoot(workspaceId) })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  const createButton = canManage && brands.length > 0 ? (
    <Button type="button" size="sm" onClick={() => setEditing('new')}>
      <Plus aria-hidden />
      {dict.campaigns.create}
    </Button>
  ) : undefined

  return (
    <div className="space-y-6">
      <PageHeader title={dict.campaigns.title} description={dict.campaigns.subtitle} actions={createButton} />
      <Kept busy={query.isPlaceholderData}>
      {query.isPending ? (
        <LoadingState rows={4} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data.length === 0 ? (
        <EmptyState icon={MegaphoneIcon} title={dict.campaigns.emptyTitle} description={dict.campaigns.emptyBody} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {query.data.map((campaign) => {
            const brand = brands.find((entry) => entry.id === campaign.brand_id)
            const period = campaign.starts_on || campaign.ends_on ? `${campaign.starts_on ? formatPlainDate(campaign.starts_on, locale) : '…'} – ${campaign.ends_on ? formatPlainDate(campaign.ends_on, locale) : '…'}` : dict.campaigns.noPeriod
            return (
              <li key={campaign.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 text-sm">
                <div className="min-w-0 flex-1 basis-64 space-y-1">
                  <p className="flex items-center gap-2 font-medium">
                    <BrandDot color={campaign.color} />
                    <span dir="auto" className="truncate">{campaign.name}</span>
                  </p>
                  <p className="flex flex-wrap gap-x-3 text-xs text-muted-foreground">
                    <span dir="auto">{brand?.name}</span>
                    <span className="tabular" suppressHydrationWarning>{period}</span>
                    {campaign.utm_campaign ? <span className="font-mono">{campaign.utm_campaign}</span> : null}
                  </p>
                </div>
                <span className="rounded-full border border-border px-2 py-0.5 text-xs">{dict.campaigns.statuses[campaign.status]}</span>
                <Button type="button" variant="outline" size="sm" onClick={() => setViewing(campaign)}>
                  {dict.campaigns.viewPosts}
                </Button>
                {canManage ? (
                  <>
                    <Button type="button" variant="ghost" size="icon-sm" aria-label={`${dict.campaigns.edit}: ${campaign.name}`} onClick={() => setEditing(campaign)}>
                      <Pencil aria-hidden />
                    </Button>
                    <Button type="button" variant="ghost" size="icon-sm" aria-label={t(dict.campaigns.deleteTitle, { name: campaign.name })} onClick={() => setDeleting(campaign)}>
                      <Trash2 aria-hidden />
                    </Button>
                  </>
                ) : null}
              </li>
            )
          })}
        </ul>
      )}
      </Kept>

      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{editing === 'new' ? dict.campaigns.create : dict.campaigns.edit}</DialogTitle>
            <DialogDescription className="sr-only">{dict.campaigns.subtitle}</DialogDescription>
          </DialogHeader>
          {editing ? <CampaignForm key={editing === 'new' ? 'new' : editing.id} campaign={editing === 'new' ? null : editing} onDone={() => setEditing(null)} /> : null}
        </DialogContent>
      </Dialog>
      <CampaignPosts campaign={viewing} onClose={() => setViewing(null)} />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={t(dict.campaigns.deleteTitle, { name: deleting?.name ?? '' })}
        description={dict.campaigns.deleteBody}
        confirmLabel={dict.common.delete}
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
      />
    </div>
  )
}

function CampaignPosts({ campaign, onClose }: { campaign: Campaign | null; onClose: () => void }) {
  const [openPost, setOpenPost] = useState<string | null>(null)
  return (
    <>
      <Dialog open={campaign !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
        <DialogContent className="max-h-[80vh] overflow-y-auto sm:max-w-xl">
          <DialogHeader>
            <DialogTitle dir="auto">{campaign?.name}</DialogTitle>
            <DialogDescription dir="auto" className="sr-only">{campaign?.name}</DialogDescription>
          </DialogHeader>
          {campaign ? <CampaignPostList key={campaign.id} campaign={campaign} onOpen={setOpenPost} /> : null}
        </DialogContent>
      </Dialog>
      <PostDetailSheet postId={openPost} onOpenChange={(open) => (open ? undefined : setOpenPost(null))} />
    </>
  )
}

function CampaignPostList({ campaign, onOpen }: { campaign: Campaign; onOpen: (postId: string) => void }) {
  const { dict } = useI18n()
  const { workspaceId, brands, can } = useApp()
  const router = useRouter()
  const list = usePosts(workspaceId, { campaign_id: campaign.id })
  if (list.isPending) return <LoadingState rows={3} />
  if (unreadable(list)) return <ErrorState error={list.error} onRetry={() => void list.refetch()} />
  const posts = list.data.pages.flatMap((page) => page.data)
  if (posts.length === 0) {
    const writable = can('posts.draft') && brands.some((brand) => brand.id === campaign.brand_id && brand.status === 'active')
    const write = () => {
      storePrefill({ brandId: campaign.brand_id, campaignId: campaign.id, caption: '', linkUrl: '' })
      router.push('/posts/new')
    }
    return (
      <EmptyState
        icon={FileTextIcon}
        title={dict.campaigns.noPosts}
        action={
          writable ? (
            <Button type="button" size="sm" onClick={write}>
              <Plus aria-hidden />
              {dict.composer.title}
            </Button>
          ) : undefined
        }
      />
    )
  }
  return (
    <div className="space-y-3">
      <ul className="divide-y divide-border rounded-lg border border-border">
        {posts.map((post) => (
          <li key={post.id}>
            <button type="button" onClick={() => onOpen(post.id)} className="flex w-full items-center justify-between gap-3 px-3 py-2.5 text-start text-sm hover:bg-muted/60">
              <span className="truncate">{postLabel(post, dict.postList.untitled)}</span>
              <StatusBadge status={post.status} />
            </button>
          </li>
        ))}
      </ul>
      <RefreshFailed query={list} />
      {list.hasNextPage ? (
        <Button type="button" variant="outline" size="sm" onClick={() => void list.fetchNextPage()} disabled={list.isFetchingNextPage}>
          <ChevronDown aria-hidden />
          {dict.common.loadMore}
        </Button>
      ) : null}
    </div>
  )
}
