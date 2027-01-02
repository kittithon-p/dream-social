'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Save, Trash2, X } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { IconButton } from '@/components/common/icon-button'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { hashtagSetsApi, hashtagSetsKey, useHashtagSets, type HashtagSet } from '@/lib/api/hashtag-sets'
import { unreadable } from '@/lib/api/query-state'
import { parseHashtagInput } from '@/lib/composer/render'
import { errorMessage } from '@/lib/errors'
import { useUnsaved } from '@/lib/hooks/use-unsaved'

import { FormSection } from './brand-form'

/** Saved groups of hashtags of one brand, inserted in the composer with one click. */
export function HashtagSetsSection({ workspaceId, brandId, canManage }: { workspaceId: string; brandId: string; canManage: boolean }) {
  const { dict, t } = useI18n()
  const copy = dict.hashtagSets
  const queryClient = useQueryClient()
  const sets = useHashtagSets(workspaceId, brandId)
  const [editing, setEditing] = useState<HashtagSet | 'new' | null>(null)
  const [deleting, setDeleting] = useState<HashtagSet | null>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: hashtagSetsKey(workspaceId, brandId) })
  const remove = useMutation({
    mutationFn: (set: HashtagSet) => hashtagSetsApi.remove(workspaceId, brandId, set.id),
    onSuccess: async () => {
      await refresh()
      toast.success(copy.deleted)
      setDeleting(null)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  return (
    <FormSection id="brand-hashtags" title={copy.title} hint={copy.hint}>
      {sets.isPending ? (
        <LoadingState rows={2} />
      ) : unreadable(sets) ? (
        <ErrorState error={sets.error} onRetry={() => void sets.refetch()} compact />
      ) : (
        <div className="grid gap-3">
          {sets.data.length === 0 ? <p className="text-sm text-muted-foreground">{copy.empty}</p> : null}
          <ul className="divide-y divide-border rounded-md border border-border bg-card empty:hidden">
            {sets.data.map((set) => (
              <li key={set.id} className="flex items-center gap-3 px-3 py-2 text-sm">
                <div className="min-w-0 flex-1">
                  <p dir="auto" className="font-medium">{set.name}</p>
                  <p dir="auto" className="truncate text-xs text-muted-foreground">{set.tags.map((tag) => `#${tag}`).join(' ')}</p>
                </div>
                {canManage ? (
                  <>
                    {/* One form at a time: another set would replace what is typed in the open one. */}
                    <IconButton label={t(copy.edit, { name: set.name })} icon={Pencil} disabled={editing !== null} onClick={() => setEditing(set)} />
                    <IconButton label={t(copy.remove, { name: set.name })} icon={Trash2} destructive disabled={editing !== null} onClick={() => setDeleting(set)} />
                  </>
                ) : null}
              </li>
            ))}
          </ul>
          {canManage ? (
            editing ? (
              <SetForm
                key={editing === 'new' ? 'new' : editing.id}
                workspaceId={workspaceId}
                brandId={brandId}
                set={editing === 'new' ? null : editing}
                onDone={async () => {
                  await refresh()
                  setEditing(null)
                }}
                onCancel={() => setEditing(null)}
              />
            ) : (
              <div>
                <Button type="button" variant="outline" size="sm" onClick={() => setEditing('new')}>
                  <Plus aria-hidden />
                  {copy.add}
                </Button>
              </div>
            )
          ) : null}
        </div>
      )}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={t(copy.deleteTitle, { name: deleting?.name ?? '' })}
        description={copy.deleteBody}
        confirmLabel={dict.common.delete}
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting)}
      />
    </FormSection>
  )
}

function SetForm({ workspaceId, brandId, set, onDone, onCancel }: { workspaceId: string; brandId: string; set: HashtagSet | null; onDone: () => Promise<void>; onCancel: () => void }) {
  const { dict } = useI18n()
  const copy = dict.hashtagSets
  const id = useId()
  const [name, setName] = useState(set?.name ?? '')
  const [text, setText] = useState(set ? set.tags.map((tag) => `#${tag}`).join(' ') : '')
  const tags = parseHashtagInput(text)
  useUnsaved(name !== (set?.name ?? '') || tags.join() !== (set?.tags ?? []).join())
  const save = useMutation({
    mutationFn: () => (set ? hashtagSetsApi.update(workspaceId, brandId, set.id, { name, tags }) : hashtagSetsApi.create(workspaceId, brandId, { name, tags })),
    onSuccess: async () => {
      toast.success(copy.saved)
      await onDone()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <form
      method="post"
      className="grid gap-3 rounded-md border border-border p-3"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-name`}>{copy.name}</Label>
        <Input id={`${id}-name`} value={name} maxLength={60} required onChange={(event) => setName(event.target.value)} />
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-tags`}>{dict.composer.hashtags}</Label>
        <Input id={`${id}-tags`} value={text} required placeholder={dict.composer.hashtagPlaceholder} onChange={(event) => setText(event.target.value)} />
      </div>
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={save.isPending || !name.trim() || tags.length === 0}>
          <Waiting pending={save.isPending} icon={<Save aria-hidden />}>{dict.common.save}</Waiting>
        </Button>
        <Button type="button" variant="outline" size="sm" onClick={onCancel}>
          <X aria-hidden />
          {dict.common.cancel}
        </Button>
      </div>
    </form>
  )
}
