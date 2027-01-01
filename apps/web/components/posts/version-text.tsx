'use client'

import { useQuery } from '@tanstack/react-query'
import { MessageCircle } from 'lucide-react'

import { useApp, useViewerTimeZone } from '@/components/app/app-context'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { postPreviewQuery } from '@/lib/api/content-hooks'
import type { PostVersion, RenderedTarget, VersionMedia } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { groupRendered, linkLeftOut, mediaDiffer, mediaOf, sentSettings } from '@/lib/composer/rendered'
import { formatDateTime } from '@/lib/datetime'
import { issueText } from '@/lib/i18n/server-text'

import { TermsFor } from '../composer/account-settings'
import { ProviderMark } from './status-badge'

/**
 * What a version sends to each account. A platform or an account may have a text, a first comment or pictures of its
 * own, so the main text alone would not show what goes out.
 */
export function VersionText({ postId, versionId, version, issues = false }: { postId: string; versionId: string; version: PostVersion | null; issues?: boolean }) {
  const { dict } = useI18n()
  const { workspaceId } = useApp()
  const preview = useQuery(postPreviewQuery(workspaceId, postId, versionId))
  if (preview.isPending) return <LoadingState rows={2} />
  if (unreadable(preview)) return <ErrorState compact error={preview.error} onRetry={() => void preview.refetch()} />
  const names = new Map((version?.targets ?? []).map((target) => [target.social_account_id, target.account_name]))
  const media = version?.media ?? []
  const groups = groupRendered(preview.data.targets, media)
  const apart = mediaDiffer(groups, media)
  return (
    <div className="space-y-2 text-sm">
      <RefreshFailed query={preview} />
      {groups.length === 0 ? <Text caption={version?.caption ?? ''} firstComment={version?.first_comment ?? ''} /> : null}
      {groups.map((group) => {
        const [first] = group
        if (!first) return null
        return (
          <div key={first.social_account_id} className="space-y-2 rounded-md border border-border p-3">
            <ul className="flex flex-wrap gap-x-3 gap-y-1 text-xs font-medium">
              {group.map((target) => (
                <li key={target.social_account_id} className="inline-flex min-w-0 items-center gap-1.5">
                  <ProviderMark provider={target.provider} />
                  <bdi className="truncate">{target.account_name || names.get(target.social_account_id)}</bdi>
                </li>
              ))}
            </ul>
            <Text caption={first.caption} firstComment={first.first_comment} />
            {linkLeftOut(first, media) ? (
              <p className="text-xs text-warning-subtle-foreground">{dict.composer.linkLeftOut}</p>
            ) : first.link_url && !first.caption.includes(first.link_url) ? (
              <p className="text-xs break-all text-muted-foreground">{first.link_url}</p>
            ) : null}
            <Settings target={first} />
            {apart ? <Pictures media={mediaOf(first, media)} /> : null}
            {issues
              ? first.issues.map((issue, index) => (
                  <p key={`${issue.code}-${index}`} className="text-xs text-destructive">
                    {issueText(issue, dict)}
                  </p>
                ))
              : null}
          </div>
        )
      })}
      {apart ? null : <Pictures media={mediaOf(groups[0]?.[0], media)} />}
      {issues ? <TermsFor targets={preview.data.targets} /> : null}
      {issues
        ? preview.data.issues
            .filter((issue) => !issue.social_account_id)
            .map((issue) => (
              <p key={issue.code} className="text-xs text-destructive">
                {issueText(issue, dict)}
              </p>
            ))
        : null}
    </div>
  )
}

/** What the platform is told besides the text. Names without a translation are those of the API that set them. */
function Settings({ target }: { target: RenderedTarget }) {
  const { dict, locale } = useI18n()
  const timeZone = useViewerTimeZone()
  const copy = dict.composer.sentSettings
  // Both come from the API as they were typed, so they are looked up in maps: an object also answers to names like "constructor".
  const own = dict.composer.accountSettings
  const switches = new Map([['allow_comment', own.comment], ['allow_duet', own.duet], ['allow_stitch', own.stitch], ['brand_organic', own.ownBrand], ['brand_content', own.paid], ['made_for_kids', own.madeForKids]])
  const names = new Map([['title', copy.title], ['privacy_level', copy.visibility], ['visibility', copy.visibility], ['scheduled_publish_time', copy.visibleFrom], ...switches])
  const levels = new Map(Object.entries(copy.levels))
  const settings = sentSettings(target)
  if (settings.length === 0) return null
  return (
    <dl className="grid gap-1 text-xs">
      {settings.map(([name, value]) => (
        <div key={name} className="flex flex-wrap gap-x-1.5">
          <dt className="text-muted-foreground">{names.get(name) ?? <code dir="ltr">{name}</code>}:</dt>
          <dd className="min-w-0 break-words" dir="auto" suppressHydrationWarning={name === 'scheduled_publish_time'}>
            {name === 'privacy_level' || name === 'visibility' ? (levels.get(value) ?? value) : name === 'scheduled_publish_time' ? formatDateTime(value, { locale, timeZone }) : switches.has(name) ? (value === 'true' ? dict.common.yes : dict.common.no) : value}
          </dd>
        </div>
      ))}
    </dl>
  )
}

function Text({ caption, firstComment }: { caption: string; firstComment: string }) {
  const { dict } = useI18n()
  return (
    <>
      <p dir="auto" className={caption ? 'break-words whitespace-pre-wrap' : 'text-muted-foreground italic'}>
        {caption || dict.composer.previewNoText}
      </p>
      {firstComment ? (
        <div className="flex gap-2 rounded-md bg-muted/60 px-2.5 py-2 text-xs">
          <MessageCircle className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" aria-hidden />
          <p dir="auto" className="min-w-0 break-words whitespace-pre-wrap">
            <span className="sr-only">{dict.composer.firstCommentPreview}: </span>
            {firstComment}
          </p>
        </div>
      ) : null}
    </>
  )
}

function Pictures({ media }: { media: VersionMedia[] }) {
  if (media.length === 0) return null
  return (
    <ul className="flex flex-wrap gap-2">
      {media.map((item) => (
        <li key={`${item.media_asset_id}-${item.target_social_account_id ?? ''}-${item.position}`} className="w-24 space-y-1">
          {item.url && item.kind !== 'video' ? (
            // eslint-disable-next-line @next/next/no-img-element -- signed, short-lived media URL
            <img src={item.url} alt={item.alt_text} className="size-24 rounded-md border border-border object-cover" />
          ) : item.url ? (
            <video src={item.url} controls className="size-24 rounded-md border border-border" aria-label={item.alt_text || item.kind} />
          ) : (
            <span className="text-xs text-muted-foreground">{item.alt_text || item.kind}</span>
          )}
          {/* The description goes out with the picture; screen readers have it from the picture itself. */}
          {item.url && item.alt_text ? (
            <p aria-hidden dir="auto" title={item.alt_text} className="line-clamp-3 text-xs break-words text-muted-foreground">
              {item.alt_text}
            </p>
          ) : null}
        </li>
      ))}
    </ul>
  )
}
