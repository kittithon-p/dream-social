'use client'

import { Repeat } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { usePostSeries } from '@/lib/api/series'

import { RepeatDialog } from './repeat-dialog'
import { SeriesDialog } from './series-dialog'

/** On a post: repeat it, or open the series it belongs to. */
export function SeriesButtons({ postId, canCreate }: { postId: string; canCreate: boolean }) {
  const { dict } = useI18n()
  const { workspaceId } = useApp()
  const series = usePostSeries(workspaceId, postId)
  const [repeat, setRepeat] = useState(false)
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      {canCreate ? (
        <Button type="button" size="sm" variant="outline" onClick={() => setRepeat(true)}>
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
      <RepeatDialog open={repeat} onOpenChange={setRepeat} postId={postId} onCreated={setOpen} />
      <SeriesDialog seriesId={open} onClose={() => setOpen(null)} />
    </>
  )
}
