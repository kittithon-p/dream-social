'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Trash2 } from 'lucide-react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { PostingScheduleSection } from '@/components/schedule/posting-schedule-section'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { isApiError } from '@/lib/api/client'
import { useBrand } from '@/lib/api/hooks'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import { DEFAULT_TIMEZONE } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { useLeft } from '@/lib/hooks/use-left'

import { BrandForm, FormSection } from './brand-form'
import { ConnectAccountStep } from './connect-account-step'
import { HashtagSetsSection } from './hashtag-sets-section'
import { WebsitesSection } from './websites-section'

function BackLink() {
  const { dict } = useI18n()
  return (
    <Link href="/brands" className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
      <ArrowLeft className="size-4 rtl:rotate-180" aria-hidden />
      {dict.brands.title}
    </Link>
  )
}

export function NewBrand() {
  const { dict } = useI18n()
  const { workspaceId, can, workspaceQuery, workspaceSummary } = useApp()
  if (!can('brands.manage')) {
    if (workspaceQuery.isPending) return <LoadingState />
    return <ForbiddenState permission="brands.manage" />
  }
  return (
    <div className="space-y-6">
      <BackLink />
      <PageHeader title={dict.brands.newTitle} description={dict.brands.subtitle} />
      <BrandForm mode="create" workspaceId={workspaceId} workspaceTimezone={workspaceSummary.timezone || DEFAULT_TIMEZONE} readOnly={false} />
    </div>
  )
}

export function BrandDetail({ brandId }: { brandId: string }) {
  const { dict, t } = useI18n()
  const router = useRouter()
  const left = useLeft()
  const queryClient = useQueryClient()
  const { workspaceId, can, workspaceSummary } = useApp()
  const brand = useBrand(workspaceId, brandId)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const canManage = can('brands.manage')

  const remove = useMutation({
    mutationFn: () => api.brands.remove(workspaceId, brandId),
    onSuccess: async () => {
      const name = brand.data?.name ?? ''
      queryClient.removeQueries({ queryKey: queryKeys.brand(workspaceId, brandId) })
      await queryClient.invalidateQueries({ queryKey: queryKeys.brands(workspaceId) })
      toast.success(t(dict.brands.deleted, { name }))
      if (!left.current) router.replace('/brands')
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  if (brand.isPending) return <LoadingState rows={6} />
  if (unreadable(brand)) {
    if (isApiError(brand.error) && brand.error.status === 404) {
      return (
        <div className="space-y-6">
          <BackLink />
          <EmptyState
            title={dict.states.notFoundTitle}
            description={dict.brands.notFound}
            action={
              <Link href="/brands" className={buttonVariants({ variant: 'outline' })}>
                {dict.brands.title}
              </Link>
            }
          />
        </div>
      )
    }
    return <ErrorState error={brand.error} onRetry={() => void brand.refetch()} />
  }

  const data = brand.data
  return (
    <div className="space-y-6">
      <BackLink />
      <PageHeader
        title={
          <span className="flex items-center gap-3">
            <span className="size-4 rounded-full ring-1 ring-black/10" style={{ backgroundColor: data.color }} aria-hidden />
            {data.name}
            {data.status === 'archived' ? <Badge variant="outline">{dict.common.archived}</Badge> : null}
          </span>
        }
        description={<span className="font-mono">{data.slug}</span>}
        eyebrow={canManage ? dict.brands.editTitle : undefined}
      />
      {canManage ? null : (
        <Alert>
          <AlertDescription>{dict.brands.readOnly}</AlertDescription>
        </Alert>
      )}
      {data.status === 'active' ? <ConnectAccountStep brandId={brandId} /> : null}
      <BrandForm
        key={data.updated_at}
        mode="edit"
        brand={data}
        workspaceId={workspaceId}
        workspaceTimezone={workspaceSummary.timezone || DEFAULT_TIMEZONE}
        readOnly={!canManage}
      />
      <PostingScheduleSection workspaceId={workspaceId} brandId={brandId} canManage={canManage} />
      <HashtagSetsSection workspaceId={workspaceId} brandId={brandId} canManage={canManage} />
      <WebsitesSection workspaceId={workspaceId} brandId={brandId} canManage={can('websites.manage')} />
      {canManage ? (
        <FormSection id="brand-danger" title={dict.brands.sections.danger} hint={dict.brands.deleteBody}>
          <div>
            <Button type="button" variant="destructive" onClick={() => setConfirmDelete(true)}>
              <Trash2 aria-hidden />
              {dict.brands.deleteConfirm}
            </Button>
          </div>
        </FormSection>
      ) : null}
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t(dict.brands.deleteTitle, { name: data.name })}
        description={dict.brands.deleteBody}
        confirmLabel={dict.brands.deleteConfirm}
        pending={remove.isPending}
        onConfirm={() => remove.mutate()}
      />
    </div>
  )
}
