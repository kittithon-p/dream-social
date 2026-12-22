'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { contentApi } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import type { MediaAsset } from '@/lib/api/content-schemas'
import { checkFile, purposeFor, putWithProgress } from '@/lib/composer/upload'
import { errorMessage } from '@/lib/errors'

export interface UploadItem {
  key: string
  name: string
  progress: number
  status: 'uploading' | 'done' | 'error'
  error?: string
}

/**
 * Upload flow (internal/media README): POST /media/uploads → PUT to the signed URL with progress →
 * POST /media/{id}/complete (magic-byte check, duplicate warning) → asset processed by the worker.
 */
export function useMediaUpload(options: { brandId: string | null; folderId?: string | null; contentKind?: string; onUploaded?: (asset: MediaAsset) => void }) {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const queryClient = useQueryClient()
  const [items, setItems] = useState<UploadItem[]>([])
  const { brandId, folderId, contentKind, onUploaded } = options

  const update = (key: string, patch: Partial<UploadItem>) => setItems((current) => current.map((item) => (item.key === key ? { ...item, ...patch } : item)))

  const upload = useCallback(
    async (files: File[]) => {
      if (!brandId) return
      for (const file of files) {
        const check = checkFile(file)
        if (!check.ok) {
          toast.error(t(check.reason === 'type' ? dict.mediaPage.rejectedType : dict.mediaPage.rejectedSize, { name: file.name }))
          continue
        }
        const key = `${file.name}-${file.size}-${globalThis.crypto.randomUUID()}`
        setItems((current) => [...current, { key, name: file.name, progress: 0, status: 'uploading' }])
        try {
          const created = await contentApi.media.createUpload(workspaceId, {
            brand_id: brandId,
            filename: file.name.slice(0, 255),
            content_type: file.type,
            size_bytes: file.size,
            purpose: purposeFor(check.kind, contentKind),
            folder_id: folderId ?? null,
          })
          await putWithProgress(created.upload.url, file, created.upload.headers, (fraction) => update(key, { progress: Math.round(fraction * 100) }))
          const completed = await contentApi.media.complete(workspaceId, created.asset.id)
          update(key, { progress: 100, status: 'done' })
          if (completed.duplicate) toast.warning(completed.duplicate.message_th || t(dict.mediaPage.duplicateWarning, { name: completed.duplicate.original_name }))
          else toast.success(t(dict.mediaPage.uploaded, { name: file.name }))
          onUploaded?.(completed.asset)
        } catch (error) {
          const message = error instanceof Error && error.message.startsWith('upload_') ? t(dict.mediaPage.uploadFailed, { name: file.name }) : errorMessage(error, dict)
          update(key, { status: 'error', error: message })
          toast.error(message)
        }
      }
      await queryClient.invalidateQueries({ queryKey: contentKeys.mediaRoot(workspaceId) })
    },
    [brandId, folderId, contentKind, onUploaded, workspaceId, queryClient, dict, t],
  )

  const clearFinished = useCallback(() => setItems((current) => current.filter((item) => item.status === 'uploading')), [])
  return { items, upload, clearFinished, uploading: items.some((item) => item.status === 'uploading') }
}
