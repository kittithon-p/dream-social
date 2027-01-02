'use client'

import { useMutation } from '@tanstack/react-query'
import { LayoutTemplate, Pencil, Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { HashtagInput } from '@/components/composer/hashtag-input'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Field } from '@/components/common/field'
import { IconButton } from '@/components/common/icon-button'
import { PageHeader } from '@/components/common/page-header'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Kept } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { contentApi } from '@/lib/api/content-endpoints'
import type { Template } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { useRevealProblem } from '@/lib/hooks/use-reveal-problem'

import { useInvalidateTemplates, useTemplates } from './template-dialogs'

export function TemplatesPanel() {
  const { dict, t } = useI18n()
  const { workspaceId, brands, selectedBrand, can, access } = useApp()
  const copy = dict.templates
  const query = useTemplates(selectedBrand?.id, true, { keep: true })
  const invalidate = useInvalidateTemplates()
  const [editing, setEditing] = useState<Template | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Template | null>(null)
  const manage = can('campaigns.manage')
  const remove = useMutation({
    mutationFn: (id: string) => contentApi.templates.remove(workspaceId, id),
    onSuccess: async () => {
      toast.success(copy.deleted)
      setDeleting(null)
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  // A shared template may only be changed by someone who sees every brand.
  const editable = (template: Template) => manage && (template.brand_id !== null || access?.all_brands)
  return (
    <div className="space-y-4">
      <PageHeader title={copy.title} description={copy.intro} />
      {manage && brands.length > 0 ? (
        <Button type="button" size="sm" onClick={() => setEditing('new')}>
          <Plus aria-hidden />
          {copy.create}
        </Button>
      ) : null}
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data.length === 0 ? (
        <Kept busy={query.isPlaceholderData}>
          <EmptyState icon={LayoutTemplate} title={copy.emptyTitle} description={copy.emptyBody} />
        </Kept>
      ) : (
        <Kept busy={query.isPlaceholderData}>
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {query.data.map((template) => {
            const brand = brands.find((entry) => entry.id === template.brand_id)
            return (
              <li key={template.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 text-sm">
                <div className="min-w-0 flex-1 basis-64 space-y-0.5">
                  <p dir="auto" className="truncate font-medium">{template.name}</p>
                  <p dir="auto" className="truncate text-xs text-muted-foreground">{template.body}</p>
                  <p className="text-xs text-muted-foreground">{template.brand_id === null ? copy.allBrands : <bdi>{brand?.name}</bdi>}</p>
                </div>
                {editable(template) ? (
                  <div className="flex gap-1">
                    <IconButton label={`${copy.edit}: ${template.name}`} icon={Pencil} onClick={() => setEditing(template)} />
                    <IconButton label={`${copy.delete}: ${template.name}`} icon={Trash2} destructive onClick={() => setDeleting(template)} />
                  </div>
                ) : null}
              </li>
            )
          })}
        </ul>
        </Kept>
      )}
      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{editing === 'new' ? copy.create : copy.edit}</DialogTitle>
            <DialogDescription>{copy.saveHint}</DialogDescription>
          </DialogHeader>
          {editing ? <TemplateForm template={editing === 'new' ? null : editing} onDone={() => setEditing(null)} /> : null}
        </DialogContent>
      </Dialog>
      <ConfirmDialog open={deleting !== null} onOpenChange={(open) => (open ? undefined : setDeleting(null))} title={copy.deleteTitle} description={t(copy.deleteBody, { name: deleting?.name ?? '' })} confirmLabel={copy.delete} pending={remove.isPending} onConfirm={() => deleting && remove.mutate(deleting.id)} />
    </div>
  )
}

function TemplateForm({ template, onDone }: { template: Template | null; onDone: () => void }) {
  const { dict } = useI18n()
  const { workspaceId, brands, selectedBrand, access } = useApp()
  const copy = dict.templates
  const invalidate = useInvalidateTemplates()
  const id = useId()
  const active = brands.filter((brand) => brand.status === 'active')
  const [name, setName] = useState(template?.name ?? '')
  const [body, setBody] = useState(template?.body ?? '')
  const [hashtags, setHashtags] = useState<string[]>(template?.hashtags ?? [])
  const [brandId, setBrandId] = useState(template ? (template.brand_id ?? '') : (selectedBrand?.id ?? active[0]?.id ?? ''))
  const [problem, setProblem] = useState<{ name: string } | null>(null)
  const formRef = useRevealProblem(problem, null)
  const save = useMutation({
    mutationFn: () => {
      const input = { name: name.trim(), body, hashtags }
      return template ? contentApi.templates.update(workspaceId, template.id, input) : contentApi.templates.create(workspaceId, { ...input, brand_id: brandId || null })
    },
    onSuccess: async () => {
      toast.success(copy.saved)
      onDone()
      await invalidate()
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <form
      method="post"
      ref={formRef}
      noValidate
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        setProblem(name.trim() ? null : { name: dict.validation.required })
        if (name.trim()) save.mutate()
      }}
    >
      <Field label={copy.name} required error={problem?.name}>
        {(control) => (
          <Input
            {...control}
            value={name}
            maxLength={120}
            onChange={(event) => {
              setName(event.target.value)
              setProblem(null)
            }}
          />
        )}
      </Field>
      {template ? null : (
        <div className="grid gap-1.5">
          <Label htmlFor={`${id}-brand`}>{dict.composer.brand}</Label>
          <NativeSelect id={`${id}-brand`} value={brandId} onChange={(event) => setBrandId(event.target.value)}>
            {access?.all_brands ? <NativeSelectOption value="">{copy.allBrands}</NativeSelectOption> : null}
            {active.map((brand) => (
              <NativeSelectOption key={brand.id} value={brand.id}>
                {brand.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </div>
      )}
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-body`}>{copy.body}</Label>
        <Textarea id={`${id}-body`} rows={5} dir="auto" value={body} onChange={(event) => setBody(event.target.value)} />
      </div>
      <HashtagInput value={hashtags} onChange={setHashtags} />
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onDone}>
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={save.isPending}>
          {dict.common.save}
        </Button>
      </DialogFooter>
    </form>
  )
}
