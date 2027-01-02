'use client'

import { useMutation } from '@tanstack/react-query'
import { X } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { FormError } from '@/components/common/field'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { contentApi } from '@/lib/api/content-endpoints'
import { errorMessage } from '@/lib/errors'
import { createResolveSchema } from '@/lib/forms/content-schemas'

import { useInvalidateContent } from './use-content-invalidate'

/** Human settlement of an UNKNOWN target: published (with the real https URL) or not published. */
export function ResolveDialog({
  open,
  onOpenChange,
  postId,
  targetId,
  accountName,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  postId: string
  targetId: string
  accountName: string
}) {
  const { dict } = useI18n()
  const { workspaceId } = useApp()
  const invalidate = useInvalidateContent()
  const id = useId()
  const [published, setPublished] = useState(true)
  const [url, setUrl] = useState('')
  const [fieldError, setFieldError] = useState<string | null>(null)
  const mutation = useMutation({
    mutationFn: (body: { published: boolean; external_url?: string }) => contentApi.posts.resolveTarget(workspaceId, postId, targetId, body),
    onSuccess: async () => {
      toast.success(dict.postDetail.resolve.done)
      await invalidate()
      onOpenChange(false)
    },
  })
  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    const parsed = createResolveSchema(dict).safeParse({ published, external_url: url })
    if (!parsed.success) {
      setFieldError(parsed.error.issues[0]?.message ?? dict.validation.required)
      return
    }
    setFieldError(null)
    mutation.mutate(published ? { published: true, external_url: parsed.data.external_url } : { published: false })
  }
  return (
    <Dialog open={open} onOpenChange={(next) => (mutation.isPending ? undefined : onOpenChange(next))}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{dict.postDetail.resolve.title}</DialogTitle>
          <DialogDescription>
            {accountName} · {dict.postDetail.resolve.description}
          </DialogDescription>
        </DialogHeader>
        <form method="post" onSubmit={submit} className="space-y-4" noValidate>
          <fieldset className="grid gap-2">
            <legend className="sr-only">{dict.postDetail.resolve.title}</legend>
            <label className="flex items-center gap-2 text-sm">
              <input type="radio" name={`${id}-r`} checked={published} onChange={() => setPublished(true)} className="size-4 accent-[var(--primary)]" />
              {dict.postDetail.resolve.published}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <input type="radio" name={`${id}-r`} checked={!published} onChange={() => setPublished(false)} className="size-4 accent-[var(--primary)]" />
              {dict.postDetail.resolve.notPublished}
            </label>
          </fieldset>
          {published ? (
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-url`}>{dict.postDetail.resolve.url}</Label>
              <Input
                id={`${id}-url`}
                type="url"
                inputMode="url"
                placeholder="https://"
                value={url}
                onChange={(event) => setUrl(event.target.value)}
                aria-invalid={fieldError ? true : undefined}
                aria-describedby={fieldError ? `${id}-err` : undefined}
              />
              {fieldError ? (
                <p id={`${id}-err`} className="text-sm text-destructive">
                  {fieldError}
                </p>
              ) : null}
            </div>
          ) : null}
          <FormError message={mutation.isError ? errorMessage(mutation.error, dict) : null} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>
              <X aria-hidden />
              {dict.common.cancel}
            </Button>
            <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
              <Waiting pending={mutation.isPending}>{dict.postDetail.resolve.confirm}</Waiting>
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
