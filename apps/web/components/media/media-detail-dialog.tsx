'use client'

import { Save, Trash2 } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Field, FormError } from '@/components/common/field'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { StatusBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { contentApi } from '@/lib/api/content-endpoints'
import { useMediaUsage } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import type { MediaAsset, MediaFolder } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { hasErrorCode } from '@/lib/composer/errors'
import { errorMessage } from '@/lib/errors'
import { intlLocale } from '@/lib/i18n'
import { unpublishedUses } from '@/lib/pages/media'

export function MediaDetailDialog({ mediaId, folders, onClose }: { mediaId: string | null; folders: MediaFolder[]; onClose: () => void }) {
  const { dict } = useI18n()
  return (
    <Dialog open={mediaId !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{dict.mediaPage.details}</DialogTitle>
          <DialogDescription className="sr-only">{dict.mediaPage.details}</DialogDescription>
        </DialogHeader>
        {mediaId ? <DetailBody key={mediaId} mediaId={mediaId} folders={folders} onClose={onClose} /> : null}
      </DialogContent>
    </Dialog>
  )
}

/** The server names at most this many uses (MediaUsage in db/queries/media.sql). */
const USAGE_LIMIT = 50

function DetailBody({ mediaId, folders, onClose }: { mediaId: string; folders: MediaFolder[]; onClose: () => void }) {
  const { workspaceId } = useApp()
  const asset = useQuery({ queryKey: [...contentKeys.mediaRoot(workspaceId), 'asset', mediaId], queryFn: () => contentApi.media.get(workspaceId, mediaId) })
  if (asset.isPending) return <LoadingState rows={4} />
  if (unreadable(asset)) return <ErrorState error={asset.error} onRetry={() => void asset.refetch()} />
  return <DetailForm asset={asset.data} folders={folders} onClose={onClose} />
}

function DetailForm({ asset, folders, onClose }: { asset: MediaAsset; folders: MediaFolder[]; onClose: () => void }) {
  const { dict, t, locale } = useI18n()
  const { workspaceId, can } = useApp()
  const canManage = can('media.manage')
  const queryClient = useQueryClient()
  const usage = useMediaUsage(workspaceId, asset.id)
  const [altText, setAltText] = useState(asset.alt_text)
  const [tags, setTags] = useState(asset.tags.join(', '))
  const [folderId, setFolderId] = useState(asset.folder_id ?? '')
  const [asking, setAsking] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [blocked, setBlocked] = useState(false)
  const refresh = () => queryClient.invalidateQueries({ queryKey: contentKeys.mediaRoot(workspaceId) })

  const save = useMutation({
    mutationFn: () =>
      contentApi.media.update(workspaceId, asset.id, {
        alt_text: altText.trim(),
        tags: tags.split(',').map((tag) => tag.trim()).filter(Boolean),
        folder_id: folderId || null,
      }),
    onSuccess: async () => {
      toast.success(dict.mediaPage.saved)
      await refresh()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const remove = useMutation({
    mutationFn: () => contentApi.media.remove(workspaceId, asset.id),
    onSuccess: async () => {
      toast.success(dict.mediaPage.deleted)
      setConfirming(false)
      onClose()
      // Do not refetch the deleted asset's own queries while the dialog is closing.
      await queryClient.invalidateQueries({ queryKey: contentKeys.mediaRoot(workspaceId), predicate: (query) => !query.queryKey.includes(asset.id) })
    },
    onError: (error) => {
      setConfirming(false)
      if (hasErrorCode(error, 'media_in_use')) setBlocked(true)
      else toast.error(errorMessage(error, dict))
    },
  })

  // The question names the posts that would lose the file, so the list has to be the current one.
  // The button stays enabled meanwhile, so the focus can come back to it.
  const askToDelete = async () => {
    if (asking) return
    setAsking(true)
    const latest = await usage.refetch()
    setAsking(false)
    if (latest.isError) toast.error(errorMessage(latest.error, dict))
    else setConfirming(true)
  }

  const losing = unpublishedUses(usage.data ?? [], dict.postList.untitled)
  const losingList = new Intl.ListFormat(intlLocale(locale)).format(losing.slice(0, 5)) + (losing.length > 5 ? ' …' : '')
  // The list is cut off there, so a post that would lose the file may be missing from it.
  const more = (usage.data?.length ?? 0) >= USAGE_LIMIT ? t(dict.mediaPage.usageLimit, { limit: USAGE_LIMIT }) : null
  const dirty = altText !== asset.alt_text || tags !== asset.tags.join(', ') || folderId !== (asset.folder_id ?? '')

  return (
    <div className="space-y-5 text-sm">
      <div className="flex justify-center rounded-md border border-border bg-muted">
        {asset.url && asset.kind === 'video' ? (
          <video src={asset.url} controls className="max-h-80" aria-label={asset.alt_text || asset.original_name} />
        ) : asset.url ? (
          // eslint-disable-next-line @next/next/no-img-element -- signed, short-lived media URL
          <img src={asset.url} alt={asset.alt_text || asset.original_name} className="max-h-80 object-contain" />
        ) : (
          <p className="p-6 text-muted-foreground">{dict.mediaPage.statuses[asset.status]}</p>
        )}
      </div>
      {asset.warning ? (
        <p role="status" className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-warning-subtle-foreground">
          {(dict.mediaPage.warnings as Record<string, string>)[asset.warning] ?? asset.warning}
        </p>
      ) : null}
      {asset.processing_error ? <FormError message={`${dict.mediaPage.processingError}: ${asset.processing_error}`} /> : null}
      <dl className="grid grid-cols-[8rem_1fr] gap-x-3 gap-y-1">
        <dt className="text-muted-foreground">{dict.mediaPage.type}</dt>
        <dd className="break-all">{asset.mime_type}</dd>
        <dt className="text-muted-foreground">{dict.mediaPage.size}</dt>
        <dd className="tabular">{formatBytes(asset.size_bytes)}</dd>
        {asset.width && asset.height ? (
          <>
            <dt className="sr-only">{dict.mediaPage.details}</dt>
            <dd className="tabular col-start-2">{t(dict.mediaPage.dimensions, { width: asset.width, height: asset.height })}</dd>
          </>
        ) : null}
        {asset.duration_ms ? (
          <dd className="tabular col-start-2">{t(dict.mediaPage.duration, { seconds: Math.round(asset.duration_ms / 1000) })}</dd>
        ) : null}
        <dt className="text-muted-foreground">{dict.mediaPage.uploadedAt}</dt>
        <dd>
          <Time value={asset.created_at} />
        </dd>
      </dl>

      <form
        method="post"
        className="grid gap-3"
        onSubmit={(event) => {
          event.preventDefault()
          save.mutate()
        }}
      >
        <Field label={dict.composer.altText}>
          {(control) => <Textarea {...control} value={altText} maxLength={1000} disabled={!canManage} onChange={(event) => setAltText(event.target.value)} />}
        </Field>
        <Field label={dict.mediaPage.tags} hint={dict.mediaPage.tagsHint}>
          {(control) => <Input {...control} value={tags} disabled={!canManage} onChange={(event) => setTags(event.target.value)} />}
        </Field>
        <Field label={dict.mediaPage.folder}>
          {(control) => (
            <NativeSelect {...control} value={folderId} disabled={!canManage} onChange={(event) => setFolderId(event.target.value)}>
              <NativeSelectOption value="">{dict.mediaPage.noFolder}</NativeSelectOption>
              {folders.map((folder) => (
                <NativeSelectOption key={folder.id} value={folder.id}>
                  {folder.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </Field>
        {canManage ? (
          <div className="flex flex-wrap justify-between gap-2">
            <Button type="submit" disabled={save.isPending}>
              <Save aria-hidden />
              {dict.common.save}
            </Button>
            <Button type="button" variant="destructive" disabled={usage.isPending} aria-busy={asking} onClick={() => void askToDelete()}>
              <Trash2 aria-hidden />
              {dict.mediaPage.delete}
            </Button>
          </div>
        ) : null}
      </form>
      {blocked ? <FormError message={dict.mediaPage.deleteBlocked} /> : null}

      <section aria-labelledby="media-usage" className="space-y-2">
        <h3 id="media-usage" className="font-semibold">
          {dict.mediaPage.usage}
        </h3>
        <RefreshFailed query={usage} />
        {usage.isPending ? (
          <LoadingState rows={1} />
        ) : unreadable(usage) ? (
          <ErrorState compact error={usage.error} onRetry={() => void usage.refetch()} />
        ) : usage.data.length === 0 ? (
          <p className="text-muted-foreground">{dict.mediaPage.noUsage}</p>
        ) : (
          <ul className="space-y-1">
            {usage.data.map((row) => (
              <li key={`${row.post_id}-${row.version_no}`} className="flex items-center justify-between gap-2">
                {/* Edits not saved yet stay when the post opens beside them. */}
                {can('posts.read') ? (
                  <Link href={`/posts/${row.post_id}`} target={dirty ? '_blank' : undefined} className="min-w-0 truncate py-2 text-primary underline">
                    {t(dict.mediaPage.usageRow, { title: row.title || dict.postList.untitled, version: row.version_no })}
                  </Link>
                ) : (
                  <span className="min-w-0 truncate py-2">{t(dict.mediaPage.usageRow, { title: row.title || dict.postList.untitled, version: row.version_no })}</span>
                )}
                <StatusBadge status={row.status} />
              </li>
            ))}
            {more ? <li className="text-xs text-muted-foreground">{more}</li> : null}
          </ul>
        )}
      </section>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={dict.mediaPage.deleteTitle}
        description={`${dict.mediaPage.deleteBody} ${
          (asset?.purge_after_hours ?? 168) < 48
            ? t(dict.mediaPage.purgeHours, { hours: asset?.purge_after_hours ?? 168 })
            : t(dict.mediaPage.purgeDays, { days: Math.floor((asset?.purge_after_hours ?? 168) / 24) })
        }${losing.length > 0 ? ` ${t(dict.mediaPage.unpublishedUse, { posts: losingList })}` : ''}${more ? ` ${more}` : ''}`}
        confirmLabel={dict.mediaPage.delete}
        pending={remove.isPending}
        onConfirm={() => remove.mutate()}
      />
    </div>
  )
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`
}
