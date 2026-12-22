'use client'

import { BookmarkPlus, LayoutTemplate } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import type { Template } from '@/lib/api/content-schemas'
import type { ComposerState } from '@/lib/composer/payload'
import { normalizeHashtags } from '@/lib/composer/render'

import { SaveTemplateDialog, UseTemplateDialog } from './template-dialogs'

/** "Use a template" and "Save as template" beside the caption. */
export function ComposerTemplates({ state, onPatch, disabled }: { state: ComposerState; onPatch: (value: Partial<ComposerState>) => void; disabled: boolean }) {
  const { dict } = useI18n()
  const { can } = useApp()
  const copy = dict.templates
  const [dialog, setDialog] = useState<'use' | 'save' | null>(null)
  const [pending, setPending] = useState<Template | null>(null)

  const apply = (template: Template) => {
    onPatch({
      caption: template.body,
      hashtags: normalizeHashtags([...state.hashtags, ...template.hashtags]),
      overrides: { ...state.overrides, ...template.platform_overrides },
    })
    setPending(null)
  }
  return (
    <div className="flex flex-wrap gap-2">
      <Button type="button" size="sm" variant="outline" disabled={disabled || !state.brandId} onClick={() => setDialog('use')}>
        <LayoutTemplate aria-hidden />
        {copy.use}
      </Button>
      {can('campaigns.manage') ? (
        <Button type="button" size="sm" variant="ghost" disabled={!state.brandId || !state.caption.trim()} onClick={() => setDialog('save')}>
          <BookmarkPlus aria-hidden />
          {copy.save}
        </Button>
      ) : null}
      <UseTemplateDialog
        open={dialog === 'use'}
        onOpenChange={(open) => setDialog(open ? 'use' : null)}
        brandId={state.brandId}
        onUse={(template) => {
          setDialog(null)
          // Writing that would be lost is asked about first.
          if (state.caption.trim() && state.caption !== template.body) setPending(template)
          else apply(template)
        }}
      />
      <ConfirmDialog open={pending !== null} onOpenChange={(open) => (open ? undefined : setPending(null))} title={copy.replaceTitle} description={copy.replaceBody} confirmLabel={copy.replace} destructive={false} onConfirm={() => pending && apply(pending)} />
      <SaveTemplateDialog open={dialog === 'save'} onOpenChange={(open) => setDialog(open ? 'save' : null)} brandId={state.brandId} content={{ body: state.caption, hashtags: state.hashtags, platform_overrides: state.overrides }} />
    </div>
  )
}
