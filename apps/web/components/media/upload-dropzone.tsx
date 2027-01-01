'use client'

import { Upload } from 'lucide-react'
import { useId, useRef, useState } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { ACCEPTED_TYPES } from '@/lib/composer/upload'
import { cn } from '@/lib/utils'

import type { UploadItem } from './use-media-upload'

/** Keyboard-operable drop zone (a real button opens the file dialog) with per-file progress. */
export function UploadDropzone({
  onFiles,
  items,
  disabled = false,
  compact = false,
}: {
  onFiles: (files: File[]) => void
  items: UploadItem[]
  disabled?: boolean
  compact?: boolean
}) {
  const { dict, t } = useI18n()
  const inputRef = useRef<HTMLInputElement>(null)
  const [over, setOver] = useState(false)
  const hintId = useId()
  return (
    <div className="space-y-2">
      <button
        type="button"
        disabled={disabled}
        aria-describedby={hintId}
        onClick={() => inputRef.current?.click()}
        onDragOver={(event) => {
          event.preventDefault()
          if (!disabled) setOver(true)
        }}
        onDragLeave={() => setOver(false)}
        onDrop={(event) => {
          event.preventDefault()
          setOver(false)
          if (!disabled) onFiles(Array.from(event.dataTransfer.files))
        }}
        className={cn(
          'flex w-full flex-col items-center justify-center gap-1.5 rounded-lg border border-dashed border-input px-4 text-center text-sm transition-colors hover:bg-muted disabled:cursor-not-allowed disabled:transition-opacity disabled:delay-400 disabled:opacity-50',
          compact ? 'py-4' : 'py-8',
          over && 'border-primary bg-accent',
        )}
      >
        <Upload className="size-5 text-muted-foreground" aria-hidden />
        <span className="font-medium">{dict.mediaPage.dropzone}</span>
        <span id={hintId} className="text-xs text-muted-foreground">
          {dict.mediaPage.dropzoneHint}
        </span>
      </button>
      <input
        ref={inputRef}
        type="file"
        multiple
        accept={Object.keys(ACCEPTED_TYPES).join(',')}
        className="sr-only"
        tabIndex={-1}
        aria-hidden
        onChange={(event) => {
          onFiles(Array.from(event.target.files ?? []))
          event.target.value = ''
        }}
      />
      {items.length > 0 ? (
        <ul className="space-y-1.5" aria-label={dict.mediaPage.upload}>
          {items.map((item) => item.rejected ? (
            <li key={item.key} role="alert" className="text-xs break-words text-destructive">
              {item.error}
            </li>
          ) : (
            <li key={item.key} className="grid gap-1 text-xs">
              <div className="flex justify-between gap-2">
                <span className="truncate">{item.status === 'uploading' ? t(dict.mediaPage.uploading, { name: item.name }) : <bdi>{item.name}</bdi>}</span>
                <span className={cn('tabular', item.status === 'error' ? 'text-destructive' : 'text-muted-foreground')}>
                  {item.status === 'error' ? item.error : t(dict.mediaPage.uploadProgress, { percent: item.progress })}
                </span>
              </div>
              <progress className="h-1.5 w-full accent-[var(--primary)]" max={100} value={item.progress} aria-label={item.name} />
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
