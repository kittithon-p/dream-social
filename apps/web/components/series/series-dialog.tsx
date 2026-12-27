'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Pause, Play, RefreshCw, Square } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { useInvalidateContent } from '@/components/posts/use-content-invalidate'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { unreadable } from '@/lib/api/query-state'
import { seriesApi, seriesKey, useSeries } from '@/lib/api/series'
import { formatDateTime } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'

/** The times of a recurring post and what became of each, with pause and stop. */
export function SeriesDialog({ seriesId, onClose }: { seriesId: string | null; onClose: () => void }) {
  const { dict } = useI18n()
  return (
    <Dialog open={seriesId !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{dict.series.title}</DialogTitle>
          <DialogDescription>{dict.series.hint}</DialogDescription>
        </DialogHeader>
        {seriesId ? <Body seriesId={seriesId} onClose={onClose} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function Body({ seriesId, onClose }: { seriesId: string; onClose: () => void }) {
  const { dict, t, locale } = useI18n()
  const copy = dict.series
  const { workspaceId, can } = useApp()
  const queryClient = useQueryClient()
  const invalidate = useInvalidateContent()
  const series = useSeries(workspaceId, seriesId)
  const [cancelPosts, setCancelPosts] = useState(false)
  const [confirmStop, setConfirmStop] = useState(false)
  const act = useMutation({
    mutationFn: (action: 'pause' | 'resume' | 'stop' | 'update-content') => seriesApi.action(workspaceId, seriesId, action, cancelPosts),
    onSuccess: async (next) => {
      queryClient.setQueryData(seriesKey(workspaceId, seriesId), next)
      setConfirmStop(false)
      toast.success(copy.saved)
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  if (series.isPending) return <LoadingState rows={4} />
  if (unreadable(series)) return <ErrorState error={series.error} onRetry={() => void series.refetch()} compact />
  const data = series.data
  const states = copy.states as Record<string, string>
  const reasons = { ...(dict.ruleCodes as Record<string, string>), ...(copy.reasons as Record<string, string>) }
  const manage = can('posts.schedule') && data.state !== 'stopped'
  return (
    <div className="grid gap-4 text-sm">
      <RefreshFailed query={series} />
      <p>
        <span className="font-medium">{states[data.state] ?? data.state}</span>
        {data.pause_reason ? <span className="text-muted-foreground"> · {reasons[data.pause_reason] ?? data.pause_reason}</span> : null}
      </p>
      {manage ? (
        <div className="grid gap-2 rounded-md border border-border p-3">
          <label className="flex items-center gap-2">
            <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={cancelPosts} onChange={(event) => setCancelPosts(event.target.checked)} />
            {copy.cancelPosts}
          </label>
          <div className="flex flex-wrap gap-2">
            {data.state === 'active' ? (
              <Button type="button" size="sm" variant="outline" disabled={act.isPending} onClick={() => act.mutate('pause')}>
                <Pause aria-hidden />
                {copy.pause}
              </Button>
            ) : (
              <Button type="button" size="sm" variant="outline" disabled={act.isPending} onClick={() => act.mutate('resume')}>
                <Play aria-hidden />
                {copy.resume}
              </Button>
            )}
            <Button type="button" size="sm" variant="destructive" disabled={act.isPending} onClick={() => setConfirmStop(true)}>
              <Square aria-hidden />
              {copy.stop}
            </Button>
            {data.content_changed ? (
              <Button type="button" size="sm" variant="outline" disabled={act.isPending} onClick={() => act.mutate('update-content')}>
                <RefreshCw aria-hidden />
                {copy.updateContent}
              </Button>
            ) : null}
          </div>
          {data.content_changed ? <p className="text-xs text-muted-foreground">{copy.contentChanged}</p> : null}
        </div>
      ) : null}
      <ul className="divide-y divide-border rounded-md border border-border">
        {(data.occurrences ?? []).map((item) => (
          <li key={item.local} className="flex flex-wrap justify-between gap-2 px-3 py-2">
            {item.post_id ? (
              <Link href={`/posts/${encodeURIComponent(item.post_id)}`} onClick={onClose} className="underline underline-offset-4">
                {formatDateTime(item.at, { locale, timeZone: data.timezone })}
              </Link>
            ) : (
              <span>{formatDateTime(item.at, { locale, timeZone: data.timezone })}</span>
            )}
            <span className="text-muted-foreground">
              {states[item.state] ?? item.state}
              {item.reason_code ? ` · ${(reasons[item.reason_code] ?? item.reason_code).split('{')[0]?.trim()}` : ''}
            </span>
          </li>
        ))}
      </ul>
      <p className="text-xs text-muted-foreground">{t(copy.zone, { timezone: data.timezone })}</p>
      <ConfirmDialog
        open={confirmStop}
        onOpenChange={setConfirmStop}
        title={copy.stopTitle}
        description={cancelPosts ? copy.stopCancelsPosts : copy.stopKeepsPosts}
        confirmLabel={copy.stop}
        onConfirm={() => act.mutate('stop')}
        pending={act.isPending}
      />
    </div>
  )
}
