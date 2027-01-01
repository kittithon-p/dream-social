'use client'

import { Check, Images as ImagesIcon, X } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Kept, WaitingText } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { useMedia } from '@/lib/api/content-hooks'
import type { MediaAsset, MediaKind } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { useAnswered } from '@/lib/hooks/use-answered'
import { useDebouncedValue } from '@/lib/hooks/use-debounced-value'
import { cn } from '@/lib/utils'

import { MediaThumb } from './media-thumb'

/** Multi-select picker over a brand's media library. */
export function MediaPickerDialog({
  open,
  onOpenChange,
  brandId,
  excludeIds,
  onPick,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  brandId: string
  excludeIds: readonly string[]
  onPick: (assets: MediaAsset[]) => void
}) {
  const { dict } = useI18n()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{dict.mediaPage.pickerTitle}</DialogTitle>
          <DialogDescription>{dict.composer.mediaHint}</DialogDescription>
        </DialogHeader>
        {open ? <PickerBody brandId={brandId} excludeIds={excludeIds} onPick={onPick} onCancel={() => onOpenChange(false)} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function PickerBody({ brandId, excludeIds, onPick, onCancel }: { brandId: string; excludeIds: readonly string[]; onPick: (assets: MediaAsset[]) => void; onCancel: () => void }) {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const [q, setQ] = useState('')
  const [kind, setKind] = useState<MediaKind | ''>('')
  const query = useDebouncedValue(q.trim(), 300)
  const media = useMedia(workspaceId, { brand_id: brandId, q: query || undefined, kind }, true, { keep: true })
  const stale = media.isPlaceholderData
  const more = useAnswered(media.hasNextPage, stale)
  const [selected, setSelected] = useState<MediaAsset[]>([])
  const assets = (media.data?.pages.flatMap((page) => page.data) ?? []).filter((asset) => !excludeIds.includes(asset.id) && asset.status !== 'quarantined')
  const toggle = (asset: MediaAsset) =>
    setSelected((current) => (current.some((item) => item.id === asset.id) ? current.filter((item) => item.id !== asset.id) : [...current, asset]))
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2">
        <Input type="search" value={q} onChange={(event) => setQ(event.target.value)} placeholder={dict.mediaPage.search} aria-label={dict.mediaPage.search} className="max-w-xs" />
        <NativeSelect value={kind} onChange={(event) => setKind(event.target.value as MediaKind | '')} aria-label={dict.mediaPage.kind}>
          <NativeSelectOption value="">{dict.mediaPage.kinds.all}</NativeSelectOption>
          <NativeSelectOption value="image">{dict.mediaPage.kinds.image}</NativeSelectOption>
          <NativeSelectOption value="video">{dict.mediaPage.kinds.video}</NativeSelectOption>
          <NativeSelectOption value="gif">{dict.mediaPage.kinds.gif}</NativeSelectOption>
        </NativeSelect>
      </div>
      <Kept busy={stale} className="max-h-[50vh] overflow-y-auto">
        {media.isPending ? (
          <LoadingState rows={3} />
        ) : unreadable(media) ? (
          <ErrorState error={media.error} onRetry={() => void media.refetch()} />
        ) : assets.length === 0 ? (
          <EmptyState icon={ImagesIcon} title={dict.mediaPage.emptyTitle} description={dict.mediaPage.emptyBody} />
        ) : (
          <ul className="grid grid-cols-3 gap-2 sm:grid-cols-5">
            {assets.map((asset) => {
              const isSelected = selected.some((item) => item.id === asset.id)
              return (
                <li key={asset.id}>
                  <button
                    type="button"
                    aria-pressed={isSelected}
                    data-choice
                    aria-label={t(dict.mediaPage.select, { name: asset.original_name })}
                    onClick={() => toggle(asset)}
                    className={cn('relative block w-full overflow-hidden rounded-md border-2', isSelected ? 'border-primary' : 'border-transparent')}
                  >
                    <MediaThumb asset={asset} className="aspect-square w-full" />
                    {isSelected ? (
                      <span className="absolute top-1 end-1 flex size-5 items-center justify-center rounded-full bg-primary text-primary-foreground">
                        <Check className="size-3.5" aria-hidden />
                      </span>
                    ) : null}
                    {asset.status !== 'ready' ? (
                      <span className="absolute inset-x-0 bottom-0 bg-black/60 px-1 text-[0.65rem] text-white">{dict.mediaPage.statuses[asset.status]}</span>
                    ) : null}
                  </button>
                </li>
              )
            })}
          </ul>
        )}
        <RefreshFailed query={media} />
        {more ? (
          <Button type="button" variant="outline" size="sm" className="mt-3" onClick={() => void media.fetchNextPage()} disabled={media.isFetchingNextPage || stale}>
            <WaitingText pending={media.isFetchingNextPage} label={dict.common.loadingMore}>{dict.common.loadMore}</WaitingText>
          </Button>
        ) : null}
      </Kept>
      <DialogFooter className="items-center">
        <p className="me-auto text-sm text-muted-foreground" role="status">
          {t(dict.mediaPage.pickerSelected, { count: selected.length })}
        </p>
        <Button type="button" variant="outline" onClick={onCancel}>
          <X aria-hidden />
          {dict.common.cancel}
        </Button>
        <Button type="button" disabled={selected.length === 0} onClick={() => onPick(selected)}>
          {dict.mediaPage.pickerConfirm}
        </Button>
      </DialogFooter>
    </div>
  )
}
