'use client'

import { Repeat } from 'lucide-react'
import { useState } from 'react'

import { IconButton } from '@/components/common/icon-button'
import { useI18n } from '@/components/providers/i18n-provider'

import { SeriesDialog } from './series-dialog'

/** The mark of a recurring post in a list; it opens the series. */
export function SeriesMark({ seriesId }: { seriesId: string }) {
  const { dict } = useI18n()
  const [open, setOpen] = useState(false)
  return (
    <>
      <IconButton label={dict.series.open} icon={Repeat} className="size-6" onClick={() => setOpen(true)} />
      <SeriesDialog seriesId={open ? seriesId : null} onClose={() => setOpen(false)} />
    </>
  )
}
