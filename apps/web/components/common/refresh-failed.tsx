'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { isStale } from '@/lib/api/query-state'
import { cn } from '@/lib/utils'

interface Refreshable {
  status: string
  data: unknown
  error: unknown
  isFetching: boolean
  refetch: () => unknown
}

/** For live data inside a dialog or sheet: the notice of the page (`StaleNotice`) lies behind it, out of reach. */
export function RefreshFailed({ query, className }: { query: Refreshable; className?: string }) {
  const { dict } = useI18n()
  if (!isStale(query)) return null
  return (
    <div role="alert" className={cn('flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground', className)}>
      <p className="min-w-0 flex-1 basis-48">{dict.states.stale}</p>
      <Button type="button" variant="outline" size="sm" disabled={query.isFetching} onClick={() => void query.refetch()}>
        {dict.common.retry}
      </Button>
    </div>
  )
}
