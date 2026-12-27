'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import type { PostDetail } from '@/lib/api/content-schemas'
import { cn } from '@/lib/utils'

/** What a version says: its caption and its pictures. */
export function PostText({ version, className }: { version: PostDetail['version']; className?: string }) {
  const { dict } = useI18n()
  return (
    <>
      <p dir="auto" className={cn('rounded-md border border-border bg-muted/40 px-3 py-2 text-sm whitespace-pre-wrap', className)}>
        {version.caption || dict.composer.previewNoText}
      </p>
      {version.media.length > 0 ? (
        <ul className="flex flex-wrap gap-2">
          {version.media.map((media) => (
            <li key={`${media.media_asset_id}-${media.position}`} className="size-16 overflow-hidden rounded border border-border bg-muted">
              {media.url && media.kind !== 'video' ? (
                // eslint-disable-next-line @next/next/no-img-element -- signed storage URLs are not optimisable by next/image
                <img src={media.url} alt={media.alt_text} className="size-full object-cover" />
              ) : (
                <span className="flex size-full items-center justify-center text-xs text-muted-foreground">{media.kind}</span>
              )}
            </li>
          ))}
        </ul>
      ) : null}
    </>
  )
}
