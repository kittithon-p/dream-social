'use client'

import { RotateCcw } from 'lucide-react'
import { useId, useRef, useState } from 'react'

import { PlatformIcon } from '@/components/common/platform-icon'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { formatFor, providerLabel } from '@/lib/composer/capabilities'
import type { ComposerState } from '@/lib/composer/payload'
import { insertAt, renderForProvider, type OverrideText, type RenderInput } from '@/lib/composer/render'

import { CharCounter } from './char-counter'
import { EmojiPicker } from './emoji-picker'

export function renderInputOf(state: ComposerState, campaignUtm = ''): RenderInput {
  return {
    caption: state.caption,
    firstComment: state.firstComment,
    linkUrl: state.linkUrl,
    utm: state.utm,
    hashtags: state.hashtags,
    overrides: state.overrides,
    campaignUtm,
  }
}

/** Central caption + per-platform override tabs with live counters and an emoji picker. */
export function CaptionEditor({
  state,
  providers,
  campaignUtm,
  onPatch,
  disabled = false,
  captionError,
}: {
  state: ComposerState
  providers: string[]
  campaignUtm: string
  onPatch: (patch: Partial<ComposerState>) => void
  disabled?: boolean
  captionError?: string
}) {
  const { dict, t } = useI18n()
  const [tab, setTab] = useState('all')
  const activeTab = tab === 'all' || providers.includes(tab) ? tab : 'all'
  const input = renderInputOf(state, campaignUtm)
  const setOverride = (provider: string, patch: OverrideText) =>
    onPatch({ overrides: { ...state.overrides, [provider]: { ...state.overrides[provider], ...patch } } })
  const resetOverride = (provider: string) => {
    const next = { ...state.overrides }
    delete next[provider]
    onPatch({ overrides: next })
  }

  return (
    <Tabs value={activeTab} onValueChange={setTab} className="gap-3">
      <TabsList className="h-auto flex-wrap justify-start">
        <TabsTrigger value="all">{dict.composer.allPlatforms}</TabsTrigger>
        {providers.map((provider) => {
          const customized = Boolean(state.overrides[provider]?.caption || state.overrides[provider]?.first_comment)
          return (
            <TabsTrigger key={provider} value={provider}>
              <PlatformIcon provider={provider} className="size-3.5" />
              {providerLabel(provider)}
              {customized ? <span className="size-1.5 rounded-full bg-primary" aria-label={dict.composer.customized} /> : null}
            </TabsTrigger>
          )
        })}
      </TabsList>

      <TabsContent value="all" className="space-y-4">
        <TextWithEmoji
          label={dict.composer.caption}
          hint={dict.composer.captionHint}
          value={state.caption}
          placeholder={dict.composer.captionPlaceholder}
          onChange={(caption) => onPatch({ caption })}
          disabled={disabled}
          error={captionError}
          rows={7}
          footer={
            providers.length > 0 ? (
              <div className="flex flex-wrap gap-1.5" aria-label={dict.composer.caption}>
                {providers.map((provider) => (
                  <CharCounter key={provider} provider={provider} chars={renderForProvider(input, provider, formatFor(provider, state.contentKind)).chars} />
                ))}
              </div>
            ) : null
          }
        />
        <TextWithEmoji
          label={dict.composer.firstComment}
          hint={dict.composer.firstCommentHint}
          value={state.firstComment}
          onChange={(firstComment) => onPatch({ firstComment })}
          disabled={disabled}
          rows={2}
        />
      </TabsContent>

      {providers.map((provider) => {
        const override = state.overrides[provider] ?? {}
        const rendered = renderForProvider(input, provider, formatFor(provider, state.contentKind))
        const customized = Boolean(override.caption || override.first_comment)
        return (
          <TabsContent key={provider} value={provider} className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-xs text-muted-foreground">{customized ? dict.composer.customized : dict.composer.usingMain}</p>
              {customized ? (
                <Button type="button" variant="ghost" size="xs" onClick={() => resetOverride(provider)} disabled={disabled}>
                  <RotateCcw aria-hidden />
                  {dict.composer.resetOverride}
                </Button>
              ) : null}
            </div>
            <TextWithEmoji
              label={t(dict.composer.overrideCaption, { platform: providerLabel(provider) })}
              hint={dict.composer.overrideHint}
              value={override.caption ?? ''}
              placeholder={state.caption.slice(0, 300)}
              onChange={(caption) => setOverride(provider, { caption })}
              disabled={disabled}
              rows={6}
              footer={<CharCounter provider={provider} chars={rendered.chars} />}
            />
            <TextWithEmoji
              label={t(dict.composer.overrideFirstComment, { platform: providerLabel(provider) })}
              hint={dict.composer.overrideHint}
              value={override.first_comment ?? ''}
              placeholder={state.firstComment.slice(0, 200)}
              onChange={(firstComment) => setOverride(provider, { first_comment: firstComment })}
              disabled={disabled}
              rows={2}
            />
          </TabsContent>
        )
      })}
    </Tabs>
  )
}

function TextWithEmoji({
  label,
  hint,
  value,
  placeholder,
  onChange,
  disabled,
  error,
  rows,
  footer,
}: {
  label: string
  hint?: string
  value: string
  placeholder?: string
  onChange: (value: string) => void
  disabled: boolean
  error?: string
  rows: number
  footer?: React.ReactNode
}) {
  const id = useId()
  const ref = useRef<HTMLTextAreaElement>(null)
  const insert = (emoji: string) => {
    const el = ref.current
    const start = el?.selectionStart ?? value.length
    const end = el?.selectionEnd ?? value.length
    const next = insertAt(value, emoji, start, end)
    onChange(next.value)
    window.requestAnimationFrame(() => {
      el?.focus()
      el?.setSelectionRange(next.caret, next.caret)
    })
  }
  const describedBy = [error ? `${id}-error` : null, hint ? `${id}-hint` : null, footer ? `${id}-footer` : null].filter(Boolean).join(' ') || undefined
  return (
    <div className="grid gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <label htmlFor={id} className="text-sm font-medium">
          {label}
        </label>
        <EmojiPicker onPick={insert} disabled={disabled} />
      </div>
      <Textarea
        ref={ref}
        id={id}
        value={value}
        rows={rows}
        placeholder={placeholder}
        disabled={disabled}
        onChange={(event) => onChange(event.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className="min-h-20 leading-relaxed"
      />
      {error ? (
        <p id={`${id}-error`} className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
      {footer ? <div id={`${id}-footer`}>{footer}</div> : null}
      {hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  )
}
