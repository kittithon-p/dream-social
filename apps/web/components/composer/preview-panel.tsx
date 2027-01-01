'use client'

import { CircleCheck, Loader2, MessageCircle, Monitor, Smartphone, TriangleAlert } from 'lucide-react'
import { useState } from 'react'

import { issueText } from '@/lib/i18n/server-text'
import { useI18n } from '@/components/providers/i18n-provider'
import { LoadingState } from '@/components/common/states'
import type { ComposerIssue, LinkPreview, PostPreview, SocialAccount, VersionMedia } from '@/lib/api/content-schemas'
import { formatFor, networkOf, providerLabel } from '@/lib/composer/capabilities'
import { countCaption } from '@/lib/composer/counting'
import type { ComposerState } from '@/lib/composer/payload'
import { LINK_INLINE_PROVIDERS, leavesLinkOut, renderForProvider } from '@/lib/composer/render'
import { cn } from '@/lib/utils'

import { MediaThumb } from '../media/media-thumb'
import { ProviderMark } from '../posts/status-badge'
import { renderInputOf } from './caption-editor'
import { CharCounter } from './char-counter'
import { LinkPreviewCard } from './link-section'

/** Live mobile/desktop preview cards per selected account, with the server's validation result. */
export function PreviewPanel({
  state,
  accounts,
  campaignUtm,
  savedMedia,
  serverPreview,
  exact,
  line,
  waiting,
  linkPreview,
}: {
  state: ComposerState
  accounts: SocialAccount[]
  campaignUtm: string
  /** Pictures of the saved version. Some may belong to a single account, which only the API can set. */
  savedMedia: readonly VersionMedia[]
  serverPreview: PostPreview | undefined
  /** The server's answer is about what is on the page now. It also knows the texts of a single account, which only the API can set. */
  exact: boolean
  /** What the line about the server's check says; nothing when there is no answer to speak of. */
  line: 'checking' | 'checked' | null
  /** The chosen accounts are still being read: not the time to ask for a choice. */
  waiting: boolean
  linkPreview: LinkPreview | null
}) {
  const { dict } = useI18n()
  const [device, setDevice] = useState<'mobile' | 'desktop'>('mobile')
  const input = renderInputOf(state, campaignUtm)
  const general = serverPreview?.issues.filter((issue) => !issue.social_account_id) ?? []
  return (
    <section aria-labelledby="composer-preview" className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="composer-preview" className="font-semibold">
          {dict.composer.sections.preview}
        </h2>
        <div role="radiogroup" aria-label={dict.composer.previewDevice} className="inline-flex rounded-md border border-border p-0.5">
          {(['mobile', 'desktop'] as const).map((option) => (
            <button
              key={option}
              type="button"
              role="radio"
              aria-checked={device === option}
              onClick={() => setDevice(option)}
              className={cn('inline-flex items-center gap-1 rounded px-2 py-1 text-xs', device === option ? 'bg-accent font-medium text-accent-foreground' : 'text-muted-foreground')}
            >
              {option === 'mobile' ? <Smartphone className="size-3.5" aria-hidden /> : <Monitor className="size-3.5" aria-hidden />}
              {option === 'mobile' ? dict.composer.previewMobile : dict.composer.previewDesktop}
            </button>
          ))}
        </div>
      </div>
      {/* Keeps its height, so that nothing below it moves when the words come. */}
      <p role="status" className="flex min-h-4 items-center gap-1.5 text-xs text-muted-foreground">
        {line === 'checking' ? <Loader2 className="size-3.5 animate-spin" aria-hidden /> : line === 'checked' ? <CircleCheck className="size-3.5" aria-hidden /> : null}
        {line === 'checking' ? dict.composer.previewChecking : line === 'checked' ? dict.composer.previewServer : null}
      </p>
      <IssueList issues={general} />
      {waiting && accounts.length === 0 ? (
        <LoadingState rows={2} />
      ) : accounts.length === 0 ? (
        <p className="rounded-md border border-dashed border-border px-4 py-8 text-center text-sm text-muted-foreground">{dict.composer.previewEmpty}</p>
      ) : (
        <ul className="space-y-4">
          {accounts.map((account) => {
            const server = serverPreview?.targets.find((target) => target.social_account_id === account.id)
            const format = (exact && server?.content_format) || formatFor(account.provider, state.contentKind)
            const rendered = renderForProvider(input, account.provider, format)
            const caption = exact && server ? server.caption : rendered.caption
            const firstComment = exact && server ? server.first_comment : rendered.firstComment
            const own = savedMedia.filter((item) => item.target_social_account_id === account.id)
            const pictures = own.length > 0 ? own.map((item) => ({ id: item.media_asset_id, kind: item.kind, thumbnailUrl: null, url: item.url, altText: item.alt_text, name: '' })) : state.media.map((item) => ({ ...item, id: item.assetId }))
            const leftOut = leavesLinkOut(account.provider, { caption, link: rendered.linkUrl }, pictures.length > 0)
            const showLinkCard = rendered.linkUrl && !leftOut && !LINK_INLINE_PROVIDERS.has(networkOf(account.provider))
            return (
              <li key={account.id} className={cn('mx-auto w-full', device === 'mobile' ? 'max-w-[22.5rem]' : 'max-w-none')}>
                <article aria-label={`${providerLabel(account.provider, dict)} · ${account.display_name}`} className="overflow-hidden rounded-xl border border-border bg-card shadow-none">
                  <header className="flex items-center gap-2.5 border-b border-border px-3 py-2">
                    <span className="flex size-8 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary" aria-hidden>
                      {account.display_name.slice(0, 1).toUpperCase()}
                    </span>
                    <div className="min-w-0 flex-1">
                      <p dir="auto" className="truncate text-sm font-medium">{account.display_name}</p>
                      <p className="text-xs text-muted-foreground">
                        <ProviderMark provider={account.provider} showLabel /> · {(dict.formats as Record<string, string>)[format] ?? format}
                      </p>
                    </div>
                    <CharCounter provider={account.provider} chars={exact && server ? countCaption(account.provider, format, server.caption) : rendered.chars} />
                  </header>
                  <div className={cn('space-y-3 px-3 py-3', device === 'desktop' && 'sm:px-4')}>
                    {caption ? (
                      <p className="text-sm leading-relaxed break-words whitespace-pre-wrap">{caption}</p>
                    ) : (
                      <p className="text-sm text-muted-foreground italic">{dict.composer.previewNoText}</p>
                    )}
                    {pictures.length > 0 ? (
                      <div className={cn('grid gap-1', pictures.length > 1 ? 'grid-cols-2' : 'grid-cols-1')}>
                        {pictures.slice(0, 4).map((item) => (
                          <MediaThumb
                            key={item.id}
                            asset={{ kind: item.kind === 'video' ? 'video' : 'image', thumbnail_url: item.thumbnailUrl, url: item.url, alt_text: item.altText, original_name: item.name, status: 'ready' }}
                            className={cn('w-full rounded', state.contentKind === 'reel' || state.contentKind === 'story' ? 'aspect-[9/16]' : 'aspect-[4/5]')}
                          />
                        ))}
                      </div>
                    ) : null}
                    {leftOut ? <p className="text-xs text-warning-subtle-foreground">{dict.composer.linkLeftOut}</p> : null}
                    {showLinkCard ? <LinkPreviewCard preview={linkPreview} loading={false} error={null} compact={device === 'mobile'} /> : null}
                    {firstComment ? (
                      <div className="flex gap-2 rounded-md bg-muted/60 px-2.5 py-2 text-xs">
                        <MessageCircle className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" aria-hidden />
                        <p className="whitespace-pre-wrap">
                          <span className="sr-only">{dict.composer.firstCommentPreview}: </span>
                          {firstComment}
                        </p>
                      </div>
                    ) : null}
                    {server && server.char_count !== countCaption(account.provider, server.content_format, server.caption).count ? (
                      <p className="tabular text-xs text-muted-foreground">
                        {dict.composer.previewServer}: {server.char_count}/{server.char_limit} ({server.count_method})
                      </p>
                    ) : null}
                    <IssueList issues={server?.issues ?? []} />
                  </div>
                </article>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

export function IssueList({ issues }: { issues: ComposerIssue[] }) {
  const { dict } = useI18n()
  if (issues.length === 0) return null
  const errors = issues.filter((issue) => issue.severity === 'error')
  const warnings = issues.filter((issue) => issue.severity === 'warning')
  return (
    <div className="space-y-2">
      {errors.length > 0 ? (
        <div className="rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2 text-xs text-destructive-subtle-foreground">
          <p className="mb-1 flex items-center gap-1.5 font-medium">
            <TriangleAlert className="size-3.5" aria-hidden />
            {dict.composer.issuesTitle}
          </p>
          <ul className="list-disc space-y-0.5 ps-5">
            {errors.map((issue, index) => (
              <li key={`${issue.code}-${index}`}>{issueText(issue, dict)}</li>
            ))}
          </ul>
        </div>
      ) : null}
      {warnings.length > 0 ? (
        <div className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-xs text-warning-subtle-foreground">
          <p className="mb-1 font-medium">{dict.composer.warningsTitle}</p>
          <ul className="list-disc space-y-0.5 ps-5">
            {warnings.map((issue, index) => (
              <li key={`${issue.code}-${index}`}>{issueText(issue, dict)}</li>
            ))}
          </ul>
        </div>
      ) : null}
    </div>
  )
}
