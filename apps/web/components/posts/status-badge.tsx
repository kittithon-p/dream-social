'use client'

import { Glyph } from '@/components/common/glyph'
import { PlatformIcon } from '@/components/common/platform-icon'
import { useI18n } from '@/components/providers/i18n-provider'
import { providerLabel } from '@/lib/composer/capabilities'
import { statusIcon } from '@/lib/icons/map'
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

/** Post / target status pill: icon and text, so that colour is never the only signal. */
export function StatusBadge({ status, className }: { status: string; className?: string }) {
  const { dict } = useI18n()
  const label = (dict.statuses as Record<string, string>)[status] ?? status
  return (
    <ToneBadge tone={STATUS_TONE[status] ?? 'muted'} status={status} className={className}>
      {label}
    </ToneBadge>
  )
}

/** A pill for any other state. `status` picks the icon, the same one for the same state everywhere. */
export function ToneBadge({ tone, status, children, className }: { tone: Tone; status: string; children: React.ReactNode; className?: string }) {
  return (
    <span className={cn('inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap', TONE_CLASS[tone], className)}>
      <Glyph icon={statusIcon(status)} className="size-3 shrink-0" />
      {children}
    </span>
  )
}

/** The platform's logo with its name for screen readers, or written next to it. */
export function ProviderMark({ provider, showLabel = false, className }: { provider: string; showLabel?: boolean; className?: string }) {
  const { dict } = useI18n()
  return (
    <span className={cn('inline-flex items-center gap-1.5', className)}>
      {/* The padding is the clear space around the mark. */}
      <span className="inline-flex size-6 shrink-0 items-center justify-center rounded border border-border bg-background" title={showLabel ? undefined : providerLabel(provider, dict)}>
        <PlatformIcon provider={provider} className="size-3.5" />
      </span>
      {showLabel ? <span>{providerLabel(provider, dict)}</span> : <span className="sr-only">{providerLabel(provider, dict)}</span>}
    </span>
  )
}

export function BrandDot({ color, className }: { color: string; className?: string }) {
  return <span className={cn('inline-block size-2.5 shrink-0 rounded-full ring-1 ring-black/10', className)} style={{ backgroundColor: color }} aria-hidden />
}
