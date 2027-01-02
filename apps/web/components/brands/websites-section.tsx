'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ExternalLink, Globe, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Field, FormError } from '@/components/common/field'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { useWebsites } from '@/lib/api/hooks'
import { api, type WebsiteInput } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import type { Website } from '@/lib/api/schemas'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createWebsiteSchema } from '@/lib/forms/schemas'

import { FormSection } from './brand-form'

const CMS_TYPES = ['none', 'ghost', 'wordpress', 'custom', 'rss'] as const
type CmsKey = (typeof CMS_TYPES)[number]

function isCms(value: string): value is CmsKey {
  return (CMS_TYPES as readonly string[]).includes(value)
}

export function WebsitesSection({ workspaceId, brandId, canManage }: { workspaceId: string; brandId: string; canManage: boolean }) {
  const { dict, t } = useI18n()
  const queryClient = useQueryClient()
  const websites = useWebsites(workspaceId, brandId)
  const [editing, setEditing] = useState<Website | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Website | null>(null)

  const remove = useMutation({
    mutationFn: (website: Website) => api.websites.remove(workspaceId, brandId, website.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.websites(workspaceId, brandId) })
      toast.success(dict.brands.websites.deleted)
      setDeleting(null)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  return (
    <FormSection id="brand-websites" title={dict.brands.sections.websites} hint={dict.brands.sections.websitesHint}>
      <div className="space-y-3">
        {websites.isPending ? (
          <LoadingState rows={2} />
        ) : unreadable(websites) ? (
          <ErrorState error={websites.error} onRetry={() => void websites.refetch()} compact />
        ) : websites.data.length === 0 ? (
          <p className="rounded-md border border-dashed border-border px-4 py-6 text-sm text-muted-foreground">{dict.brands.websites.empty}</p>
        ) : (
          <ul className="divide-y divide-border rounded-md border border-border bg-card">
            {websites.data.map((website) => (
              <li key={website.id} className="flex items-center gap-3 px-4 py-3">
                <Globe className="size-4 shrink-0 text-muted-foreground" aria-hidden />
                <div className="min-w-0 flex-1">
                  <p dir="auto" className="truncate text-sm font-medium">{website.name}</p>
                  <a
                    href={website.url}
                    target="_blank"
                    rel="noreferrer noopener"
                    className="inline-flex max-w-full items-center gap-1 truncate text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
                  >
                    <span dir="auto" className="truncate">{website.url}</span>
                    <ExternalLink className="size-3 shrink-0" aria-hidden />
                  </a>
                </div>
                <Badge variant="outline">{isCms(website.cms_type) ? dict.brands.websites.cmsTypes[website.cms_type] : website.cms_type}</Badge>
                {canManage ? (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button type="button" variant="ghost" size="icon-sm" aria-label={`${dict.common.moreActions}: ${website.name}`}>
                        <MoreHorizontal aria-hidden />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onSelect={() => setEditing(website)} className="gap-2">
                        <Pencil className="size-4" aria-hidden />
                        {dict.common.edit}
                      </DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => setDeleting(website)} className="gap-2 text-destructive focus:text-destructive">
                        <Trash2 className="size-4" aria-hidden />
                        {dict.common.delete}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                ) : null}
              </li>
            ))}
          </ul>
        )}
        {canManage ? (
          <Button type="button" variant="outline" onClick={() => setEditing('new')}>
            <Plus aria-hidden />
            {dict.brands.websites.add}
          </Button>
        ) : null}
      </div>

      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        <DialogContent>
          {editing !== null ? (
            <WebsiteForm workspaceId={workspaceId} brandId={brandId} website={editing === 'new' ? null : editing} onDone={() => setEditing(null)} />
          ) : null}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => (open ? undefined : setDeleting(null))}
        title={t(dict.brands.websites.deleteTitle, { name: deleting?.name ?? '' })}
        description={dict.brands.websites.deleteBody}
        confirmLabel={dict.common.delete}
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting)}
      />
    </FormSection>
  )
}

function WebsiteForm({ workspaceId, brandId, website, onDone }: { workspaceId: string; brandId: string; website: Website | null; onDone: () => void }) {
  const { dict } = useI18n()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({
    resolver: zodResolver(createWebsiteSchema(dict)),
    defaultValues: {
      name: website?.name ?? '',
      url: website?.url ?? 'https://',
      cms_type: website && isCms(website.cms_type) ? website.cms_type : ('none' as CmsKey),
    },
  })
  const mutation = useMutation({
    mutationFn: (values: WebsiteInput) =>
      website ? api.websites.update(workspaceId, brandId, website.id, values) : api.websites.create(workspaceId, brandId, values),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.websites(workspaceId, brandId) })
      toast.success(website ? dict.brands.websites.updated : dict.brands.websites.created)
      onDone()
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['name', 'url', 'cms_type'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors } = form.formState
  return (
    <form
      method="post"
      noValidate
      className="grid gap-4"
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        mutation.mutate(values)
      })}
    >
      <DialogHeader>
        <DialogTitle>{website ? dict.brands.websites.editTitle : dict.brands.websites.addTitle}</DialogTitle>
        <DialogDescription>{dict.brands.sections.websitesHint}</DialogDescription>
      </DialogHeader>
      <FormError message={formError} />
      <Field label={dict.brands.websites.name} error={errors.name?.message} required>
        {(props) => <Input {...props} {...form.register('name')} />}
      </Field>
      <Field label={dict.brands.websites.url} error={errors.url?.message} required>
        {(props) => <Input {...props} type="url" inputMode="url" spellCheck={false} className="font-mono" {...form.register('url')} />}
      </Field>
      <Field label={dict.brands.websites.cmsType} error={errors.cms_type?.message} required>
        {(props) => (
          <NativeSelect {...props} className="w-full" {...form.register('cms_type')}>
            {CMS_TYPES.map((type) => (
              <NativeSelectOption key={type} value={type}>
                {dict.brands.websites.cmsTypes[type]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <DialogFooter>
        <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
          <Waiting pending={mutation.isPending} label={dict.common.saving}>{dict.common.save}</Waiting>
        </Button>
      </DialogFooter>
    </form>
  )
}
