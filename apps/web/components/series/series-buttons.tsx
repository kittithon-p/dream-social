'use client'

import { Repeat } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { usePostSeries } from '@/lib/api/series'

import { RepeatDialog } from './repeat-dialog'
import { SeriesDialog } from './series-dialog'

/**
 * On a post: repeat it, or open the series it belongs to. `versionId` is the version shown next to the buttons;
 * `locked` while what it sends to each account is not on the screen yet, or its brand takes no new posts.
 */
export function SeriesButtons({ postId, versionId, canCreate, locked }: { postId: string; versionId: string; canCreate: boolean; locked: boolean }) {
  const { dict } = useI18n()
  const { workspaceId } = useApp()
  const series = usePostSeries(workspaceId, postId)
  // The version on the screen when the button was pressed: one saved meanwhile has not been seen.
  const [repeat, setRepeat] = useState<string | null>(null)
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      {canCreate ? (
        <Button type="button" size="sm" variant="outline" onClick={() => setRepeat(versionId)} disabled={locked}>
          <Repeat aria-hidden />
          {dict.series.repeat}
        </Button>
      ) : null}
      {series.data?.map((item) => (
        <Button key={item.id} type="button" size="sm" variant="outline" onClick={() => setOpen(item.id)}>
          <Repeat aria-hidden />
          {dict.series.title}
        </Button>
      ))}
      <RepeatDialog versionId={repeat} onClose={() => setRepeat(null)} postId={postId} onCreated={setOpen} />
      <SeriesDialog seriesId={open} onClose={() => setOpen(null)} />
    </>
  )
}
