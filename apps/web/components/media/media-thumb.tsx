'use client'

import { Film, ImageOff } from 'lucide-react'

import type { MediaAsset } from '@/lib/api/content-schemas'
import { cn } from '@/lib/utils'

/** Thumbnail of a media asset (signed URL), with a neutral placeholder while processing or for videos. */
export function MediaThumb({ asset, className }: { asset: Pick<MediaAsset, 'kind' | 'thumbnail_url' | 'url' | 'alt_text' | 'original_name' | 'status'>; className?: string }) {
  const src = asset.thumbnail_url ?? (asset.kind !== 'video' ? asset.url : null)
  return (
    <span className={cn('relative flex items-center justify-center overflow-hidden bg-muted', className)}>
      {src ? (
        // eslint-disable-next-line @next/next/no-img-element -- short-lived signed storage URLs bypass next/image
        <img src={src} alt={asset.alt_text || asset.original_name} className="size-full object-cover" loading="lazy" />
      ) : asset.kind === 'video' ? (
        <Film className="size-6 text-muted-foreground" aria-hidden />
      ) : (
        <ImageOff className="size-6 text-muted-foreground" aria-hidden />
      )}
      {asset.kind === 'video' && src ? <Film className="absolute right-1 bottom-1 size-4 rounded bg-black/60 p-0.5 text-white" aria-hidden /> : null}
    </span>
  )
}
