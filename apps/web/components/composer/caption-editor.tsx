'use client'

import { RotateCcw, TriangleAlert } from 'lucide-react'
import { useId, useRef, useState } from 'react'

import { PlatformIcon } from '@/components/common/platform-icon'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { capabilityKey, capabilityReason, formatFor, providerLabel } from '@/lib/composer/capabilities'
import type { ComposerState } from '@/lib/composer/payload'
import { insertAt, overrideToSave, ownOrMain, renderForProvider, type OverrideText, type RenderInput } from '@/lib/composer/render'
import { cn } from '@/lib/utils'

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
  noComment,
  onPatch,
  disabled = false,
  captionError,
}: {
  state: ComposerState
  providers: string[]
  campaignUtm: string
  /** Chosen platforms that cannot take a first comment. */
  noComment: string[]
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
          const customized = isCustomized(state.overrides[provider])
          return (
            <TabsTrigger key={provider} value={provider}>
              <PlatformIcon provider={provider} className="size-3.5" />
              {providerLabel(provider, dict)}
              {customized ? <span className="size-1.5 rounded-full bg-primary" aria-label={dict.composer.customized} /> : null}
            </TabsTrigger>
          )
        })}
      </TabsList>

      {/* The main caption is in another tab: its error would not be seen. */}
      {captionError && activeTab !== 'all' ? (
        <p role="alert" data-field-error className="text-sm text-destructive">
          {captionError}
        </p>
      ) : null}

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
          notice={
            noComment.length > 0 ? (
              <NoFirstComment
                // A platform with a comment of its own does not get this one.
                urgent={state.firstComment.trim() !== '' && noComment.some((provider) => ownOrMain(state.overrides[provider]?.first_comment, state.firstComment) === state.firstComment)}
              >
                {t(dict.composer.firstCommentUnsupported, { platforms: noComment.map((p) => providerLabel(p, dict)).join(', ') })}
                {noComment.length < providers.length ? ` ${dict.composer.firstCommentElsewhere}` : null}
              </NoFirstComment>
            ) : null
          }
        />
      </TabsContent>

      {providers.map((provider) => {
        const override = state.overrides[provider] ?? {}
        const rendered = renderForProvider(input, provider, formatFor(provider, state.contentKind))
        const customized = isCustomized(override)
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
              label={t(dict.composer.overrideCaption, { platform: providerLabel(provider, dict) })}
              hint={dict.composer.overrideHint}
              value={override.caption ?? ''}
              placeholder={override.caption === null ? undefined : state.caption.slice(0, 300)}
              onChange={(caption) => setOverride(provider, { caption })}
              disabled={disabled}
              rows={6}
              footer={<CharCounter provider={provider} chars={rendered.chars} />}
              notice={override.caption === null ? <LeftOut /> : null}
            />
            <TextWithEmoji
              label={t(dict.composer.overrideFirstComment, { platform: providerLabel(provider, dict) })}
              hint={dict.composer.overrideHint}
              value={override.first_comment ?? ''}
              placeholder={override.first_comment === null ? undefined : state.firstComment.slice(0, 200)}
              onChange={(firstComment) => setOverride(provider, { first_comment: firstComment })}
              disabled={disabled}
              rows={2}
              notice={
                override.first_comment === null ? (
                  <LeftOut />
                ) : noComment.includes(provider) ? (
                  <NoFirstComment urgent={Boolean(override.first_comment?.trim() || state.firstComment.trim())}>
                    {capabilityReason(capabilityKey(provider, formatFor(provider, state.contentKind)), 'first_comment', dict) ??
                      t(dict.composer.firstCommentUnsupported, { platforms: providerLabel(provider, dict) })}
                  </NoFirstComment>
                ) : null
              }
            />
          </TabsContent>
        )
      })}
    </Tabs>
  )
}

const isCustomized = (override: OverrideText | undefined) => override !== undefined && Object.keys(overrideToSave(override)).length > 0

/** An empty field usually stands for the main text. Not here: the API asked for none, and the page keeps that. */
function LeftOut() {
  const { dict } = useI18n()
  return <p className="text-xs text-warning-subtle-foreground">{dict.composer.overrideNone}</p>
}

/** Said under the comment itself, so that nobody has to look for the reason beside the accounts. */
function NoFirstComment({ urgent, children }: { urgent: boolean; children: React.ReactNode }) {
  return (
    <p role="status" className={cn('flex items-start gap-1.5 text-xs', urgent ? 'text-destructive' : 'text-muted-foreground')}>
      <TriangleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden />
      <span>{children}</span>
    </p>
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
  notice,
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
  notice?: React.ReactNode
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
  const describedBy = [error ? `${id}-error` : null, hint ? `${id}-hint` : null, footer ? `${id}-footer` : null, notice ? `${id}-notice` : null].filter(Boolean).join(' ') || undefined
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
      {notice ? <div id={`${id}-notice`}>{notice}</div> : null}
      {hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  )
}
