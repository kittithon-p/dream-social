'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pause, Play, RefreshCw, Square } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { TermsFor } from '@/components/composer/account-settings'
import { VersionText } from '@/components/posts/version-text'
import { useInvalidateContent } from '@/components/posts/use-content-invalidate'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { contentApi } from '@/lib/api/content-endpoints'
import { postPreviewQuery } from '@/lib/api/content-hooks'
import type { PostDetail } from '@/lib/api/content-schemas'
import { takeOver, unreadable } from '@/lib/api/query-state'
import { seriesApi, seriesKey, useSeries, type Series } from '@/lib/api/series'
import { formatDateTime } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { timeReasons } from '@/lib/pages/series'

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
  // Stopping cannot be undone, and neither can pausing when it takes the posts along.
  const [ending, setEnding] = useState<'pause' | 'stop' | null>(null)
  // The text the coming posts would take over, as it was read when the button was pressed: that one is adopted, no later one.
  const [adopting, setAdopting] = useState<PostDetail | null>(null)
  const onSuccess = async (next: Series) => {
    await takeOver(queryClient, seriesKey(workspaceId, seriesId), next)
    setEnding(null)
    setAdopting(null)
    toast.success(copy.saved)
    await invalidate()
  }
  const onError = (error: unknown) => {
    setAdopting(null)
    toast.error(errorMessage(error, dict))
  }
  const act = useMutation({ mutationFn: (action: 'pause' | 'resume' | 'stop') => seriesApi.action(workspaceId, seriesId, action, cancelPosts), onSuccess, onError })
  const read = useMutation({
    mutationFn: async (postId: string) => {
      const detail = await contentApi.posts.get(workspaceId, postId)
      // Read before the question opens: nobody answers for a text that could not be shown.
      await queryClient.fetchQuery(postPreviewQuery(workspaceId, postId, detail.version.id))
      return detail
    },
    onSuccess: setAdopting,
    onError,
  })
  const shown = useQuery({ ...postPreviewQuery(workspaceId, adopting?.post.id ?? '', adopting?.version.id ?? ''), enabled: adopting !== null })
  const adopt = useMutation({ mutationFn: (versionId: string) => seriesApi.updateContent(workspaceId, seriesId, versionId), onSuccess, onError })
  const busy = act.isPending || read.isPending || adopt.isPending
  if (series.isPending) return <LoadingState rows={4} />
  if (unreadable(series)) return <ErrorState error={series.error} onRetry={() => void series.refetch()} compact />
  const data = series.data
  const states = copy.states as Record<string, string>
  const reasons = timeReasons(dict)
  const manage = can('posts.schedule') && data.state !== 'stopped'
  // Whoever confirms the text answers for it: with the right to publish, the next posts go out without an approval.
  const afterwards = can('posts.publish') && !data.made_by_ai ? copy.approvalSkipped : copy.approvalNeeded
  return (
    <div className="grid gap-4 text-sm">
      <RefreshFailed query={series} />
      <p>
        <span className="font-medium">{states[data.state] ?? data.state}</span>
        {data.pause_reason ? <span className="text-muted-foreground"> · {reasons[data.pause_reason] ?? data.pause_reason}</span> : null}
      </p>
      {data.state === 'stopped' ? null : <p className="text-muted-foreground">{data.skips_approval ? copy.approvalSkipped : copy.approvalNeeded}</p>}
      {manage ? (
        <div className="grid gap-2 rounded-md border border-border p-3">
          <label className="flex items-center gap-2">
            <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={cancelPosts} onChange={(event) => setCancelPosts(event.target.checked)} />
            {copy.cancelPosts}
          </label>
          <div className="flex flex-wrap gap-2">
            {data.state === 'active' ? (
              <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => (cancelPosts ? setEnding('pause') : act.mutate('pause'))}>
                <Pause aria-hidden />
                {copy.pause}
              </Button>
            ) : (
              <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => act.mutate('resume')}>
                <Play aria-hidden />
                {copy.resume}
              </Button>
            )}
            <Button type="button" size="sm" variant="destructive" disabled={busy} onClick={() => setEnding('stop')}>
              <Square aria-hidden />
              {copy.stop}
            </Button>
            {data.content_changed ? (
              <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => read.mutate(data.source_post_id)}>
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
              {item.reason_code ? ` · ${reasons[item.reason_code] ?? item.reason_code}` : ''}
            </span>
          </li>
        ))}
      </ul>
      <p className="text-xs text-muted-foreground">{t(copy.zone, { timezone: data.timezone })}</p>
      <ConfirmDialog
        open={ending !== null}
        onOpenChange={(open) => (open ? undefined : setEnding(null))}
        title={ending === 'pause' ? copy.pauseTitle : copy.stopTitle}
        description={ending === 'pause' ? copy.pauseCancelsPosts : cancelPosts ? copy.stopCancelsPosts : copy.stopKeepsPosts}
        confirmLabel={ending === 'pause' ? copy.pause : copy.stop}
        onConfirm={() => ending && act.mutate(ending)}
        pending={act.isPending}
      />
      <ConfirmDialog
        open={adopting !== null}
        onOpenChange={(open) => (open ? undefined : setAdopting(null))}
        title={copy.updateContent}
        description={[copy.contentChanged, afterwards].join(copy.contentChanged.endsWith('。') ? '' : ' ')}
        confirmLabel={copy.updateContent}
        onConfirm={() => adopting && adopt.mutate(adopting.version.id)}
        pending={adopt.isPending}
        ready={shown.data !== undefined}
        destructive={false}
      >
        {adopting ? (
          <>
            <VersionText postId={adopting.post.id} versionId={adopting.version.id} version={adopting.version} />
            <TermsFor targets={adopting.version.targets} />
          </>
        ) : null}
      </ConfirmDialog>
    </div>
  )
}
