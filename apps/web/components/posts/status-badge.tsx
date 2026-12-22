'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { providerLabel } from '@/lib/composer/capabilities'
import { cn } from '@/lib/utils'

type Tone = 'success' | 'warning' | 'danger' | 'info' | 'muted'

const TONE_CLASS: Record<Tone, string> = {
  success: 'bg-success-subtle text-success-subtle-foreground border-success/30',
  warning: 'bg-warning-subtle text-warning-subtle-foreground border-warning/30',
  danger: 'bg-destructive-subtle text-destructive-subtle-foreground border-destructive/30',
  info: 'bg-accent text-accent-foreground border-primary/20',
  muted: 'bg-muted text-muted-foreground border-border',
}

const STATUS_TONE: Record<string, Tone> = {
  PUBLISHED: 'success',
  APPROVED: 'info',
  SCHEDULED: 'info',
  QUEUED: 'info',
  PROCESSING: 'info',
  PENDING_REVIEW: 'warning',
  PAUSED: 'warning',
  PARTIALLY_PUBLISHED: 'warning',
  UNKNOWN: 'warning',
  FAILED: 'danger',
  REJECTED: 'danger',
  DRAFT: 'muted',
  CANCELLED: 'muted',
  EXPIRED: 'muted',
}

export function toneClass(tone: Tone): string {
  return TONE_CLASS[tone]
}

/** Post / target status pill. Text always present (colour is never the only signal). */
export function StatusBadge({ status, className }: { status: string; className?: string }) {
  const { dict } = useI18n()
  const label = (dict.statuses as Record<string, string>)[status] ?? status
  return (
    <span className={cn('inline-flex shrink-0 items-center rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap', TONE_CLASS[STATUS_TONE[status] ?? 'muted'], className)}>
      {label}
    </span>
  )
}

export function ToneBadge({ tone, children, className }: { tone: Tone; children: React.ReactNode; className?: string }) {
  return <span className={cn('inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap', TONE_CLASS[tone], className)}>{children}</span>
}

const PROVIDER_MONO: Record<string, string> = {
  facebook: 'FB',
  instagram: 'IG',
  threads: 'TH',
  x: 'X',
  tiktok: 'TT',
  youtube: 'YT',
  linkedin: 'IN',
  pinterest: 'PI',
  line_oa: 'LN',
  google_business: 'GB',
  bluesky: 'BS',
  mastodon: 'MA',
  mock: 'MK',
}

/** Small monogram + platform name (no third-party logos are bundled). */
export function ProviderMark({ provider, showLabel = false, className }: { provider: string; showLabel?: boolean; className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-1.5', className)}>
      <span
        className="tabular inline-flex h-5 min-w-6 items-center justify-center rounded border border-border bg-muted px-1 font-mono text-[0.65rem] font-semibold text-foreground"
        aria-hidden={showLabel}
        title={providerLabel(provider)}
      >
        {PROVIDER_MONO[provider] ?? provider.slice(0, 2).toUpperCase()}
      </span>
      {showLabel ? <span>{providerLabel(provider)}</span> : <span className="sr-only">{providerLabel(provider)}</span>}
    </span>
  )
}

export function BrandDot({ color, className }: { color: string; className?: string }) {
  return <span className={cn('inline-block size-2.5 shrink-0 rounded-full ring-1 ring-black/10', className)} style={{ backgroundColor: color }} aria-hidden />
}
