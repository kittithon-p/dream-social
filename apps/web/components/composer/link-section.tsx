'use client'

import { useQuery } from '@tanstack/react-query'
import { ExternalLink, Link2 } from 'lucide-react'

import { useApp } from '@/components/app/app-context'
import { Field } from '@/components/common/field'
import { Kept } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Input } from '@/components/ui/input'
import { contentApi } from '@/lib/api/content-endpoints'
import { keepInWorkspace } from '@/lib/api/content-hooks'
import type { LinkPreview } from '@/lib/api/content-schemas'
import { providerLabel } from '@/lib/composer/capabilities'
import type { ComposerState } from '@/lib/composer/payload'
import { buildLink, isHttpUrl, UTM_KEYS } from '@/lib/composer/render'
import { errorMessage } from '@/lib/errors'
import { useDebouncedValue } from '@/lib/hooks/use-debounced-value'
import { useSlow } from '@/lib/hooks/use-slow'

export function useLinkPreview(url: string) {
  const { workspaceId, can } = useApp()
  const debounced = useDebouncedValue(url.trim(), 600)
  return useQuery({
    queryKey: ['workspaces', workspaceId, 'link-preview', debounced],
    queryFn: ({ signal }) => contentApi.linkPreview(workspaceId, debounced, signal),
    enabled: can('posts.draft') && isHttpUrl(debounced),
    staleTime: 10 * 60_000,
    retry: false,
    placeholderData: keepInWorkspace(workspaceId),
  })
}

export function LinkSection({
  state,
  providers,
  campaignUtm,
  onPatch,
  disabled = false,
  linkError,
}: {
  state: ComposerState
  providers: string[]
  campaignUtm: string
  onPatch: (patch: Partial<ComposerState>) => void
  disabled?: boolean
  linkError?: string
}) {
  const { dict, t } = useI18n()
  const preview = useLinkPreview(state.linkUrl)
  const valid = isHttpUrl(state.linkUrl.trim())
  return (
    <div className="space-y-4">
      <Field label={dict.composer.link} hint={dict.composer.linkHint} error={linkError} optional>
        {(props) => (
          <Input
            {...props}
            type="url"
            inputMode="url"
            value={state.linkUrl}
            placeholder={dict.composer.linkPlaceholder}
            disabled={disabled}
            onChange={(event) => onPatch({ linkUrl: event.target.value })}
          />
        )}
      </Field>
      {valid ? (
        <>
          {/* The card of the link before stays until the one of the new link is there. */}
          <Kept busy={preview.isPlaceholderData}>
            <LinkPreviewCard preview={preview.data ?? null} loading={preview.isFetching} error={preview.isError ? errorMessage(preview.error, dict) : null} />
          </Kept>
          <details className="rounded-md border border-border px-3 py-2">
            <summary className="cursor-pointer text-sm font-medium">{dict.composer.utm}</summary>
            <p className="mt-2 text-xs text-muted-foreground">{dict.composer.utmHint}</p>
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              {UTM_KEYS.map((key) => (
                <Field key={key} label={<span className="font-mono text-xs">{dict.composer.utmFields[key]}</span>} optional>
                  {(props) => (
                    <Input
                      {...props}
                      value={state.utm[key] ?? ''}
                      disabled={disabled}
                      onChange={(event) => onPatch({ utm: { ...state.utm, [key]: event.target.value } })}
                      className="font-mono text-sm"
                    />
                  )}
                </Field>
              ))}
            </div>
            {providers.length > 0 ? (
              <ul className="mt-3 space-y-1.5">
                {providers.map((provider) => (
                  <li key={provider} className="text-xs">
                    <span className="text-muted-foreground">{t(dict.composer.utmResult, { platform: providerLabel(provider, dict) })}: </span>
                    <code className="font-mono break-all">{buildLink(state.linkUrl.trim(), state.utm, provider, campaignUtm)}</code>
                  </li>
                ))}
              </ul>
            ) : null}
          </details>
        </>
      ) : null}
    </div>
  )
}

export function LinkPreviewCard({ preview, loading, error, compact = false }: { preview: LinkPreview | null; loading: boolean; error: string | null; compact?: boolean }) {
  const { dict } = useI18n()
  const loadingLong = useSlow(loading && !preview)
  if (loadingLong && !preview) {
    return (
      <p role="status" className="text-xs text-muted-foreground">
        {dict.composer.linkPreviewLoading}
      </p>
    )
  }
  if (error) return <p className="text-xs text-destructive">{error}</p>
  if (!preview) return null
  const host = (() => {
    try {
      return new URL(preview.final_url || preview.url).host
    } catch {
      return preview.url
    }
  })()
  if (!preview.title && !preview.description && !preview.image_url) {
    return <p className="text-xs text-muted-foreground">{dict.composer.linkPreviewEmpty}</p>
  }
  return (
    <div className="overflow-hidden rounded-md border border-border bg-card" aria-label={dict.composer.linkPreview}>
      {preview.image_url && !compact ? (
        // eslint-disable-next-line @next/next/no-img-element -- remote OpenGraph image of an arbitrary site
        <img src={preview.image_url} alt="" className="aspect-[1.91/1] w-full object-cover" referrerPolicy="no-referrer" loading="lazy" />
      ) : null}
      <div className="space-y-0.5 px-3 py-2">
        <p className="flex items-center gap-1 text-xs text-muted-foreground uppercase">
          <Link2 className="size-3" aria-hidden />
          {preview.site_name || host}
        </p>
        {preview.title ? <p dir="auto" className="line-clamp-2 text-sm font-medium">{preview.title}</p> : null}
        {preview.description && !compact ? <p className="line-clamp-2 text-xs text-muted-foreground">{preview.description}</p> : null}
        {!compact ? (
          <a href={preview.final_url || preview.url} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 text-xs text-primary underline-offset-4 hover:underline">
            <ExternalLink className="size-3" aria-hidden />
            {host}
          </a>
        ) : null}
      </div>
    </div>
  )
}
