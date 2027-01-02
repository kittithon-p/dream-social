'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { FolderPlus, Images as ImagesIcon, Pencil, Save, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { Glyph } from '@/components/common/glyph'
import { Kept, WaitingText } from '@/components/common/waiting'
import { fileIcon, statusIcon } from '@/lib/icons/map'
import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { BrandDot } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { contentApi } from '@/lib/api/content-endpoints'
import { useMedia, useMediaFolders } from '@/lib/api/content-hooks'
import { contentKeys } from '@/lib/api/content-keys'
import type { MediaFolder, MediaKind } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { useAnswered } from '@/lib/hooks/use-answered'
import { useDebouncedValue } from '@/lib/hooks/use-debounced-value'
import { flattenFolders } from '@/lib/pages/folders'
import { cn } from '@/lib/utils'

import { MediaDetailDialog } from './media-detail-dialog'
import { MediaThumb } from './media-thumb'
import { UploadDropzone } from './upload-dropzone'
import { useMediaUpload } from './use-media-upload'

export function MediaLibrary() {
  const { dict } = useI18n()
  const { can, selectedBrand } = useApp()
  if (!can('media.read')) return <ForbiddenState permission="media.read" />
  return (
    <div className="space-y-6">
      <PageHeader title={dict.mediaPage.title} description={dict.mediaPage.subtitle} />
      {selectedBrand ? <Library key={selectedBrand.id} brandId={selectedBrand.id} /> : <ChooseBrand />}
    </div>
  )
}

function Library({ brandId }: { brandId: string }) {
  const { dict, t } = useI18n()
  const { workspaceId, can } = useApp()
  const canManage = can('media.manage')
  const [folderId, setFolderId] = useState<string>('')
  const [kind, setKind] = useState<MediaKind | ''>('')
  const [search, setSearch] = useState('')
  const [tag, setTag] = useState('')
  const [openId, setOpenId] = useState<string | null>(null)
  const q = useDebouncedValue(search.trim(), 300)
  const tagQuery = useDebouncedValue(tag.trim(), 300)
  const folders = useMediaFolders(workspaceId, brandId)
  const media = useMedia(workspaceId, { brand_id: brandId, folder_id: folderId || undefined, kind, q: q || undefined, tag: tagQuery || undefined }, true, { keep: true })
  const stale = media.isPlaceholderData
  const filtered = useAnswered(Boolean(q || tagQuery || kind), stale)
  const more = useAnswered(media.hasNextPage, stale)
  const uploader = useMediaUpload({ brandId, folderId: folderId || null })
  const assets = media.data?.pages.flatMap((page) => page.data) ?? []

  return (
    <div className="grid gap-6 lg:grid-cols-[14rem_minmax(0,1fr)]">
      <FolderPanel brandId={brandId} folders={folders.data ?? []} error={folders.error} selected={folderId} onSelect={setFolderId} canManage={canManage} />
      <div className="min-w-0 space-y-4">
        {canManage ? <UploadDropzone items={uploader.items} onFiles={(files) => void uploader.upload(files)} /> : null}
        <div className="flex flex-wrap gap-2">
          <Input type="search" className="max-w-xs" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={dict.mediaPage.search} aria-label={dict.mediaPage.search} />
          <NativeSelect value={kind} onChange={(event) => setKind(event.target.value as MediaKind | '')} aria-label={dict.mediaPage.kind}>
            <NativeSelectOption value="">{dict.mediaPage.kinds.all}</NativeSelectOption>
            <NativeSelectOption value="image">{dict.mediaPage.kinds.image}</NativeSelectOption>
            <NativeSelectOption value="video">{dict.mediaPage.kinds.video}</NativeSelectOption>
            <NativeSelectOption value="gif">{dict.mediaPage.kinds.gif}</NativeSelectOption>
          </NativeSelect>
          <Input className="max-w-40" value={tag} onChange={(event) => setTag(event.target.value)} placeholder={dict.mediaPage.tagPlaceholder} aria-label={dict.mediaPage.tag} />
        </div>
        <Kept busy={stale} className="space-y-4">
        {media.isPending ? (
          <LoadingState rows={4} />
        ) : unreadable(media) ? (
          <ErrorState error={media.error} onRetry={() => void media.refetch()} />
        ) : assets.length === 0 ? (
          filtered ? (
            <EmptyState
              icon={ImagesIcon}
              title={dict.mediaPage.noMatches}
              action={
                <Button type="button" variant="outline" size="sm" onClick={() => { setSearch(''); setTag(''); setKind('') }}>
                  {dict.mediaPage.clearFilters}
                </Button>
              }
            />
          ) : (
            <EmptyState art="media" icon={ImagesIcon} title={dict.mediaPage.emptyTitle} description={canManage ? dict.mediaPage.emptyBody : dict.mediaPage.emptyReadOnly} />
          )
        ) : (
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4 xl:grid-cols-5">
            {assets.map((asset) => (
              <li key={asset.id}>
                <button type="button" onClick={() => setOpenId(asset.id)} aria-label={t(dict.mediaPage.preview, { name: asset.original_name })} className="block w-full overflow-hidden rounded-md border border-border bg-card text-start hover:border-primary">
                  <MediaThumb asset={asset} className="aspect-square w-full" />
                  <span dir="auto" className="block truncate px-2 pt-1.5 text-xs">{asset.original_name}</span>
                  {asset.duplicate_of ? <span className="block px-2 text-xs font-medium text-warning-subtle-foreground">{dict.mediaPage.duplicateMark}</span> : null}
                  <span className="flex items-center gap-1 px-2 pb-1.5 text-xs text-muted-foreground"><FileGlyph kind={asset.kind} status={asset.warning ? 'error' : asset.status} />{asset.warning ? dict.mediaPage.needsAttention : asset.status === 'ready' ? dict.mediaPage.kinds[asset.kind] : dict.mediaPage.statuses[asset.status]}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
        {more ? (
          <Button type="button" variant="outline" disabled={media.isFetchingNextPage || stale} onClick={() => void media.fetchNextPage()}>
            <WaitingText pending={media.isFetchingNextPage} label={dict.common.loadingMore}>{dict.common.loadMore}</WaitingText>
          </Button>
        ) : null}
        </Kept>
      </div>
      <MediaDetailDialog mediaId={openId} folders={folders.data ?? []} onClose={() => setOpenId(null)} />
    </div>
  )
}

type FolderDialog = { mode: 'create' } | { mode: 'rename'; folder: MediaFolder } | null

function FolderPanel({
  brandId,
  folders,
  error,
  selected,
  onSelect,
  canManage,
}: {
  brandId: string
  folders: MediaFolder[]
  error: unknown
  selected: string
  onSelect: (folderId: string) => void
  canManage: boolean
}) {
  const { dict } = useI18n()
  const { workspaceId } = useApp()
  const queryClient = useQueryClient()
  const [dialog, setDialog] = useState<FolderDialog>(null)
  const [deleting, setDeleting] = useState<MediaFolder | null>(null)
  const [name, setName] = useState('')
  const refresh = () => queryClient.invalidateQueries({ queryKey: contentKeys.mediaRoot(workspaceId) })
  const onError = (failure: unknown) => toast.error(errorMessage(failure, dict))

  const save = useMutation({
    mutationFn: () =>
      dialog?.mode === 'rename'
        ? contentApi.media.updateFolder(workspaceId, dialog.folder.id, { name: name.trim() })
        : contentApi.media.createFolder(workspaceId, { brand_id: brandId, name: name.trim(), parent_id: selected || null }),
    onSuccess: async () => {
      if (dialog?.mode === 'create') toast.success(dict.mediaPage.folderCreated)
      setDialog(null)
      await refresh()
    },
    onError,
  })
  const remove = useMutation({
    mutationFn: (folderId: string) => contentApi.media.removeFolder(workspaceId, folderId),
    onSuccess: async (_result, folderId) => {
      toast.success(dict.mediaPage.folderDeleted)
      setDeleting(null)
      if (selected === folderId) onSelect('')
      await refresh()
    },
    onError,
  })

  const tree = flattenFolders(folders)
  return (
    <nav aria-label={dict.mediaPage.folders} className="space-y-2">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold">{dict.mediaPage.folders}</h2>
        {canManage ? (
          <Button type="button" variant="ghost" size="icon-sm" aria-label={dict.mediaPage.newFolder} onClick={() => { setName(''); setDialog({ mode: 'create' }) }}>
            <FolderPlus aria-hidden />
          </Button>
        ) : null}
      </div>
      {error ? <ErrorState compact error={error} /> : null}
      <ul className="space-y-0.5 text-sm">
        <li>
          <button type="button" aria-current={selected === '' ? 'true' : undefined} onClick={() => onSelect('')} className={cn('w-full rounded-md px-2 py-1.5 text-start hover:bg-muted', selected === '' && 'bg-accent font-medium text-accent-foreground')}>
            {dict.mediaPage.allFiles}
          </button>
        </li>
        {tree.map(({ folder, depth }) => (
          <li key={folder.id} className="flex items-center gap-0.5" style={{ paddingLeft: depth * 12 }}>
            <button type="button" aria-current={selected === folder.id ? 'true' : undefined} onClick={() => onSelect(folder.id)} className={cn('min-w-0 flex-1 truncate rounded-md px-2 py-1.5 text-start hover:bg-muted', selected === folder.id && 'bg-accent font-medium text-accent-foreground')}>
              {folder.name}
            </button>
            {canManage && selected === folder.id ? (
              <>
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`${dict.mediaPage.renameFolder} ${folder.name}`} onClick={() => { setName(folder.name); setDialog({ mode: 'rename', folder }) }}>
                  <Pencil aria-hidden />
                </Button>
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`${dict.mediaPage.deleteFolder} ${folder.name}`} onClick={() => setDeleting(folder)}>
                  <Trash2 aria-hidden />
                </Button>
              </>
            ) : null}
          </li>
        ))}
      </ul>
      <Dialog open={dialog !== null} onOpenChange={(open) => (open ? undefined : setDialog(null))}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>{dialog?.mode === 'rename' ? dict.mediaPage.renameFolder : dict.mediaPage.newFolder}</DialogTitle>
            <DialogDescription className="sr-only">{dict.mediaPage.folderName}</DialogDescription>
          </DialogHeader>
          <form
            method="post"
            className="space-y-4"
            onSubmit={(event) => {
              event.preventDefault()
              if (name.trim()) save.mutate()
            }}
          >
            <Input autoFocus aria-label={dict.mediaPage.folderName} placeholder={dict.mediaPage.folderName} value={name} maxLength={120} onChange={(event) => setName(event.target.value)} />
            <DialogFooter>
              <Button type="submit" disabled={!name.trim() || save.isPending}>
                <Save aria-hidden />
                {dict.common.save}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={dict.mediaPage.deleteFolder}
        description={dict.mediaPage.deleteFolderBody}
        confirmLabel={dict.mediaPage.deleteFolder}
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
      />
    </nav>
  )
}

/** The file type, or the state when the file is not usable yet. */
function FileGlyph({ kind, status }: { kind: string; status: string }) {
  return <Glyph icon={status === 'ready' ? fileIcon(kind) : statusIcon(status)} className="size-3 shrink-0" />
}

/** The library belongs to one brand: the choice is offered here, not only in the bar above. */
function ChooseBrand() {
  const { dict } = useI18n()
  const { brands, setBrand } = useApp()
  const active = brands.filter((brand) => brand.status === 'active')
  return (
    <EmptyState
      icon={ImagesIcon}
      title={dict.mediaPage.chooseBrand}
      description={dict.mediaPage.selectBrand}
      action={
        <div className="flex flex-wrap justify-center gap-2">
          {active.map((brand) => (
            <Button key={brand.id} type="button" variant="outline" size="sm" onClick={() => setBrand(brand.id)}>
              <BrandDot color={brand.color} />
              <bdi>{brand.name}</bdi>
            </Button>
          ))}
        </div>
      }
    />
  )
}
