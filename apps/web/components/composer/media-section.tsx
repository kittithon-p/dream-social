'use client'

import { ArrowDown, ArrowUp, Images, X } from 'lucide-react'
import { useCallback, useState } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { MediaAsset } from '@/lib/api/content-schemas'
import type { ComposerMedia } from '@/lib/composer/payload'

import { MediaPickerDialog } from '../media/media-picker-dialog'
import { MediaThumb } from '../media/media-thumb'
import { UploadDropzone } from '../media/upload-dropzone'
import { useMediaUpload } from '../media/use-media-upload'

export function toComposerMedia(asset: MediaAsset): ComposerMedia {
  return {
    assetId: asset.id,
    altText: asset.alt_text,
    kind: asset.kind,
    status: asset.status,
    url: asset.url,
    thumbnailUrl: asset.thumbnail_url,
    name: asset.original_name,
  }
}

/** Attachments: drag & drop upload with progress, library picker, alt text and ordering. */
export function MediaSection({
  brandId,
  contentKind,
  media,
  onChange,
  disabled = false,
  canUpload,
  canBrowse,
}: {
  brandId: string
  contentKind: string
  media: ComposerMedia[]
  onChange: (updater: (current: ComposerMedia[]) => ComposerMedia[]) => void
  disabled?: boolean
  canUpload: boolean
  canBrowse: boolean
}) {
  const { dict, t } = useI18n()
  const [pickerOpen, setPickerOpen] = useState(false)
  const onUploaded = useCallback((asset: MediaAsset) => onChange((current) => [...current, toComposerMedia(asset)]), [onChange])
  const uploader = useMediaUpload({ brandId: brandId || null, contentKind, onUploaded })
  const move = (index: number, delta: number) =>
    onChange((current) => {
      const next = [...current]
      const [item] = next.splice(index, 1)
      if (item) next.splice(index + delta, 0, item)
      return next
    })
  return (
    <div className="space-y-3">
      {media.length > 0 ? (
        <ol className="space-y-2">
          {media.map((item, index) => (
            <li key={item.assetId} className="flex items-start gap-3 rounded-md border border-border p-2">
              <MediaThumb
                asset={{ kind: item.kind === 'video' ? 'video' : item.kind === 'gif' ? 'gif' : 'image', thumbnail_url: item.thumbnailUrl, url: item.url, alt_text: item.altText, original_name: item.name, status: 'ready' }}
                className="size-16 shrink-0 rounded"
              />
              <div className="grid min-w-0 flex-1 gap-1">
                <p className="truncate text-xs text-muted-foreground">
                  {index + 1}. {item.name || item.assetId.slice(0, 8)}
                  {item.status !== 'ready' ? ` · ${t(dict.composer.mediaStatus, { status: (dict.mediaPage.statuses as Record<string, string>)[item.status] ?? item.status })}` : ''}
                </p>
                <label className="sr-only" htmlFor={`alt-${item.assetId}`}>
                  {dict.composer.altText}
                </label>
                <Input
                  id={`alt-${item.assetId}`}
                  value={item.altText}
                  disabled={disabled}
                  maxLength={1000}
                  placeholder={`${dict.composer.altText} · ${dict.composer.altTextHint}`}
                  onChange={(event) => {
                    const altText = event.target.value
                    onChange((current) => current.map((entry) => (entry.assetId === item.assetId ? { ...entry, altText } : entry)))
                  }}
                  className="h-8 text-sm"
                />
              </div>
              <div className="flex shrink-0 flex-col gap-1">
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`${dict.composer.moveUp} ${index + 1}`} disabled={disabled || index === 0} onClick={() => move(index, -1)}>
                  <ArrowUp aria-hidden />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${dict.composer.moveDown} ${index + 1}`}
                  disabled={disabled || index === media.length - 1}
                  onClick={() => move(index, 1)}
                >
                  <ArrowDown aria-hidden />
                </Button>
              </div>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`${dict.composer.removeMedia} ${index + 1}`}
                disabled={disabled}
                onClick={() => onChange((current) => current.filter((entry) => entry.assetId !== item.assetId))}
              >
                <X aria-hidden />
              </Button>
            </li>
          ))}
        </ol>
      ) : null}
      {!brandId && (canUpload || canBrowse) ? <p className="text-sm text-muted-foreground">{dict.composer.validation.brandRequired}</p> : null}
      {canUpload ? <UploadDropzone compact onFiles={(files) => void uploader.upload(files)} items={uploader.items} disabled={disabled || !brandId} /> : null}
      {canBrowse ? (
        <Button type="button" variant="outline" size="sm" onClick={() => setPickerOpen(true)} disabled={disabled || !brandId}>
          <Images aria-hidden />
          {dict.composer.pickFromLibrary}
        </Button>
      ) : null}
      {brandId ? (
        <MediaPickerDialog
          open={pickerOpen}
          onOpenChange={setPickerOpen}
          brandId={brandId}
          excludeIds={media.map((item) => item.assetId)}
          onPick={(assets) => {
            onChange((current) => [...current, ...assets.map(toComposerMedia)])
            setPickerOpen(false)
          }}
        />
      ) : null}
    </div>
  )
}
