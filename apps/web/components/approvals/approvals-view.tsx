'use client'

import { BadgeCheck as BadgeCheckIcon } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { BrandDot, ToneBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { usePendingApprovals } from '@/lib/api/content-hooks'
import type { ApprovalRequest } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'

import { ReviewSheet } from './review-sheet'

export function ApprovalsView() {
  const { can } = useApp()
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  return <ApprovalList />
}

function ApprovalList() {
  const { dict, t } = useI18n()
  const { workspaceId, brands, selectedBrand } = useApp()
  const query = usePendingApprovals(workspaceId)
  const [reviewing, setReviewing] = useState<ApprovalRequest | null>(null)
  const requests = (query.data ?? []).filter((request) => !selectedBrand || request.brand_id === selectedBrand.id)
  const kinds = dict.contentKinds as Record<string, string>

  return (
    <div className="space-y-6">
      <PageHeader title={dict.approvalsPage.title} description={dict.approvalsPage.subtitle} />
      {query.isPending ? (
        <LoadingState rows={4} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : requests.length === 0 ? (
        <EmptyState art="approvals" icon={BadgeCheckIcon} title={dict.approvalsPage.emptyTitle} description={dict.approvalsPage.emptyBody} />
      ) : (
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {requests.map((request) => {
            const brand = brands.find((entry) => entry.id === request.brand_id)
            const label = request.title.trim() || request.caption.trim().split('\n')[0] || dict.postList.untitled
            return (
              <li key={request.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 text-sm">
                <div className="min-w-0 flex-1 basis-64 space-y-1">
                  <p className="truncate font-medium">{label}</p>
                  <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                    {brand ? (
                      <span className="flex items-center gap-1.5">
                        <BrandDot color={brand.color} />
                        <bdi>{brand.name}</bdi>
                      </span>
                    ) : null}
                    <span>{kinds[request.content_kind] ?? request.content_kind}</span>
                    <Time value={request.submitted_at} />
                    <span>{t(dict.approvalsPage.levels, { approved: request.levels_approved, required: request.levels_required })}</span>
                  </p>
                </div>
                <ToneBadge tone={request.risk_level === 'high' ? 'danger' : request.risk_level === 'normal' ? 'info' : 'muted'} status={`risk_${request.risk_level}`}>{dict.riskLevels[request.risk_level]}</ToneBadge>
                <Button type="button" size="sm" variant="outline" onClick={() => setReviewing(request)} aria-label={`${dict.approvalsPage.review}: ${label}`}>
                  {dict.approvalsPage.review}
                </Button>
              </li>
            )
          })}
        </ul>
      )}
      <ReviewSheet request={reviewing} onClose={() => setReviewing(null)} />
    </div>
  )
}
