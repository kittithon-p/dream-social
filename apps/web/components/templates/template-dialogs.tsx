'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LayoutTemplate } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { contentApi, type TemplateInput } from '@/lib/api/content-endpoints'
import { keepInWorkspace } from '@/lib/api/content-hooks'
import type { Template } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'

export const templatesKey = (workspaceId: string, brandId?: string) => ['workspaces', workspaceId, 'templates', brandId ?? 'all'] as const

export function useTemplates(brandId?: string, enabled = true, { keep = false }: { keep?: boolean } = {}) {
  const { workspaceId } = useApp()
  return useQuery({ queryKey: templatesKey(workspaceId, brandId), queryFn: () => contentApi.templates.list(workspaceId, brandId), enabled, placeholderData: keep ? keepInWorkspace(workspaceId) : undefined })
}

export function useInvalidateTemplates() {
  const { workspaceId } = useApp()
  const queryClient = useQueryClient()
  return () => queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'templates'] })
}

/** Keeps a caption, its hashtags and its per-platform texts under a name, to start later posts from. */
export function SaveTemplateDialog({ open, onOpenChange, brandId, content }: { open: boolean; onOpenChange: (open: boolean) => void; brandId: string; content: Pick<TemplateInput, 'body' | 'hashtags' | 'platform_overrides'> }) {
  const { dict } = useI18n()
  const copy = dict.templates
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{copy.save}</DialogTitle>
          <DialogDescription>{copy.saveHint}</DialogDescription>
        </DialogHeader>
        {open ? <SaveForm brandId={brandId} content={content} onDone={() => onOpenChange(false)} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function SaveForm({ brandId, content, onDone }: { brandId: string; content: Pick<TemplateInput, 'body' | 'hashtags' | 'platform_overrides'>; onDone: () => void }) {
  const { dict } = useI18n()
  const { workspaceId, access } = useApp()
  const copy = dict.templates
  const id = useId()
  const [name, setName] = useState('')
  const [shared, setShared] = useState(false)
  const invalidate = useInvalidateTemplates()
  const save = useMutation({
    mutationFn: () => contentApi.templates.create(workspaceId, { ...content, name: name.trim(), brand_id: shared ? null : brandId }),
    onSuccess: async () => {
      toast.success(copy.saved)
      onDone()
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <form
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        if (name.trim()) save.mutate()
      }}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-name`}>{copy.name}</Label>
        <Input id={`${id}-name`} value={name} maxLength={120} required onChange={(event) => setName(event.target.value)} />
      </div>
      {access?.all_brands ? (
        <div className="flex items-center gap-2">
          <Checkbox id={`${id}-shared`} checked={shared} onCheckedChange={(value) => setShared(value === true)} />
          <Label htmlFor={`${id}-shared`} className="font-normal">
            {copy.shareAll}
          </Label>
        </div>
      ) : null}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onDone}>
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={!name.trim() || save.isPending}>
          {dict.common.save}
        </Button>
      </DialogFooter>
    </form>
  )
}

/** Lists the templates of the brand (and the shared ones); choosing one hands it to the composer. */
export function UseTemplateDialog({ open, onOpenChange, brandId, onUse }: { open: boolean; onOpenChange: (open: boolean) => void; brandId: string; onUse: (template: Template) => void }) {
  const { dict } = useI18n()
  const copy = dict.templates
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{copy.use}</DialogTitle>
          <DialogDescription>{copy.useHint}</DialogDescription>
        </DialogHeader>
        {open ? <Choices brandId={brandId} onUse={onUse} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function Choices({ brandId, onUse }: { brandId: string; onUse: (template: Template) => void }) {
  const { dict } = useI18n()
  const query = useTemplates(brandId)
  if (query.isPending) return <LoadingState rows={3} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  if (query.data.length === 0) return <EmptyState icon={LayoutTemplate} title={dict.templates.emptyTitle} description={dict.templates.emptyBody} />
  return (
    <ul className="divide-y divide-border rounded-lg border border-border">
      {query.data.map((template) => (
        <li key={template.id}>
          <button type="button" className="block w-full px-3 py-2.5 text-start hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring" onClick={() => onUse(template)}>
            <span dir="auto" className="block truncate text-sm font-medium">
              {template.name}
            </span>
            <span dir="auto" className="line-clamp-2 text-xs text-muted-foreground">
              {template.body}
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}
