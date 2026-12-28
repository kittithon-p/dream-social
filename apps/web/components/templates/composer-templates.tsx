'use client'

import { BookmarkPlus, LayoutTemplate } from 'lucide-react'
import { useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import type { Template } from '@/lib/api/content-schemas'
import { templateReplaces, type ComposerState } from '@/lib/composer/payload'
import { compactOverrides, normalizeHashtags } from '@/lib/composer/render'

import { SaveTemplateDialog, UseTemplateDialog } from './template-dialogs'

/** "Use a template": stands above the caption, because it replaces what is written there. */
export function UseTemplate({ state, onPatch, disabled }: { state: ComposerState; onPatch: (value: Partial<ComposerState>) => void; disabled: boolean }) {
  const { dict } = useI18n()
  const copy = dict.templates
  const [open, setOpen] = useState(false)
  const [pending, setPending] = useState<Template | null>(null)

  const apply = (template: Template) => {
    onPatch({
      caption: template.body,
      hashtags: normalizeHashtags([...state.hashtags, ...template.hashtags]),
      // A template holds empty texts from fields that were emptied while it was written: they mean the main text.
      overrides: { ...state.overrides, ...compactOverrides(template.platform_overrides) },
    })
    setPending(null)
  }
  return (
    <div>
      <Button type="button" size="sm" variant="outline" disabled={disabled || !state.brandId} onClick={() => setOpen(true)}>
        <LayoutTemplate aria-hidden />
        {copy.use}
      </Button>
      <UseTemplateDialog
        open={open}
        onOpenChange={setOpen}
        brandId={state.brandId}
        onUse={(template) => {
          setOpen(false)
          // Writing that would be lost is asked about first.
          if (templateReplaces(state, template)) setPending(template)
          else apply(template)
        }}
      />
      <ConfirmDialog open={pending !== null} onOpenChange={(open) => (open ? undefined : setPending(null))} title={copy.replaceTitle} description={copy.replaceBody} confirmLabel={copy.replace} destructive={false} onConfirm={() => pending && apply(pending)} />
    </div>
  )
}

/** "Save as template": stands below the text it saves. */
export function SaveAsTemplate({ state }: { state: ComposerState }) {
  const { dict } = useI18n()
  const { can } = useApp()
  const [open, setOpen] = useState(false)
  if (!can('campaigns.manage')) return null
  return (
    <div>
      <Button type="button" size="sm" variant="ghost" disabled={!state.brandId || !state.caption.trim()} onClick={() => setOpen(true)}>
        <BookmarkPlus aria-hidden />
        {dict.templates.save}
      </Button>
      <SaveTemplateDialog open={open} onOpenChange={setOpen} brandId={state.brandId} content={{ body: state.caption, hashtags: state.hashtags, platform_overrides: compactOverrides(state.overrides) }} />
    </div>
  )
}
