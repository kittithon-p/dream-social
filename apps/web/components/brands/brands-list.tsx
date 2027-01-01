'use client'

import { Plus, Tag as TagIcon } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { unreadable } from '@/lib/api/query-state'
import { languageName } from '@/lib/i18n/language'
import { useI18n } from '@/components/providers/i18n-provider'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'

export function BrandsList() {
  const { dict, t, locale } = useI18n()
  const { brands, brandsQuery, can } = useApp()
  const [showArchived, setShowArchived] = useState(false)
  const canManage = can('brands.manage')
  const visible = showArchived ? brands : brands.filter((brand) => brand.status === 'active')
  const archivedCount = brands.length - brands.filter((brand) => brand.status === 'active').length

  const createButton = canManage ? (
    <Link href="/brands/new" className={buttonVariants()}>
      <Plus aria-hidden />
      {dict.brands.create}
    </Link>
  ) : null

  return (
    <div className="space-y-6">
      <PageHeader title={dict.brands.title} description={dict.brands.subtitle} actions={createButton} />
      {!can('brands.read') ? (
        <ForbiddenState permission="brands.read" />
      ) : brandsQuery.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(brandsQuery) ? (
        <ErrorState error={brandsQuery.error} onRetry={() => void brandsQuery.refetch()} />
      ) : brands.length === 0 ? (
        <EmptyState icon={TagIcon} title={dict.brands.emptyTitle} description={dict.brands.emptyBody} action={createButton} />
      ) : (
        <div className="space-y-4">
          {archivedCount > 0 ? (
            <div className="flex items-center gap-2">
              <Switch id="show-archived" checked={showArchived} onCheckedChange={setShowArchived} />
              <Label htmlFor="show-archived" className="text-sm font-normal">
                {dict.brands.showArchived} <span className="tabular text-muted-foreground">({archivedCount})</span>
              </Label>
            </div>
          ) : null}
          {visible.length === 0 ? (
            <EmptyState icon={TagIcon} title={dict.brands.emptyTitle} description={dict.brands.emptyArchivedOnly} />
          ) : (
            <div className="overflow-hidden rounded-lg border border-border bg-card">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="ps-5">{dict.brands.columns.name}</TableHead>
                    <TableHead className="hidden md:table-cell">{dict.brands.columns.timezone}</TableHead>
                    <TableHead className="hidden sm:table-cell">{dict.brands.columns.language}</TableHead>
                    <TableHead className="hidden lg:table-cell">{dict.brands.columns.approval}</TableHead>
                    <TableHead className="pe-5 text-end">{dict.brands.columns.updated}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {visible.map((brand) => (
                    <TableRow key={brand.id} className="relative">
                      <TableCell className="ps-5">
                        <div className="flex items-center gap-3">
                          <span className="size-3 shrink-0 rounded-full ring-1 ring-black/10" style={{ backgroundColor: brand.color }} aria-hidden />
                          <div className="min-w-0">
                            <Link
                              href={`/brands/${brand.id}`}
                              className="font-medium after:absolute after:inset-0 hover:text-primary focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-ring"
                            >
                              <bdi>{brand.name}</bdi>
                            </Link>
                            <p className="font-mono text-xs text-muted-foreground">{brand.slug}</p>
                          </div>
                          {brand.status === 'archived' ? <Badge variant="outline">{dict.common.archived}</Badge> : null}
                        </div>
                      </TableCell>
                      <TableCell className="hidden text-muted-foreground md:table-cell">{brand.timezone}</TableCell>
                      <TableCell className="hidden text-muted-foreground sm:table-cell" suppressHydrationWarning>
                        {languageName(brand.default_language, locale)}
                      </TableCell>
                      <TableCell className="hidden text-muted-foreground lg:table-cell">
                        {t(dict.brands.approvalSummary, {
                          mode: dict.brands.approvalModes[brand.approval_policy.mode],
                          levels: brand.approval_policy.levels,
                        })}
                      </TableCell>
                      <TableCell className={cn('pe-5 text-end text-muted-foreground')}>
                        <Time value={brand.updated_at} relative className="tabular text-sm" />
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
