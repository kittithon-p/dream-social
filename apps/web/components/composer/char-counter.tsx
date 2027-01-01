'use client'

import { PlatformIcon } from '@/components/common/platform-icon'
import { useI18n } from '@/components/providers/i18n-provider'
import type { CharCount } from '@/lib/composer/counting'
import { providerLabel } from '@/lib/composer/capabilities'
import { cn } from '@/lib/utils'

/** Live per-platform character counter: count/max with the platform's counting rule as a tooltip. */
export function CharCounter({ provider, chars, className }: { provider: string; chars: CharCount; className?: string }) {
  const { dict, t } = useI18n()
  const ratio = chars.count / chars.max
  const label = t(dict.composer.charCountLabel, { platform: providerLabel(provider, dict), count: chars.count, max: chars.max })
  return (
    <span
      title={`${label} · ${dict.composer.countMethods[chars.method]}`}
      className={cn(
        'tabular inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs',
        chars.over ? 'border-destructive/40 bg-destructive-subtle text-destructive-subtle-foreground' : ratio > 0.9 ? 'border-warning/40 bg-warning-subtle text-warning-subtle-foreground' : 'border-border text-muted-foreground',
        className,
      )}
    >
      <span className="inline-flex items-center gap-1 font-medium" aria-hidden>
        <PlatformIcon provider={provider} className="size-3" />
        {providerLabel(provider, dict)}
      </span>
      <span aria-hidden>{t(dict.composer.charCount, { count: chars.count, max: chars.max })}</span>
      {chars.over ? <span aria-hidden>· {t(dict.composer.charOver, { count: chars.count - chars.max })}</span> : null}
      <span className="sr-only">
        {label}
        {chars.over ? ` · ${t(dict.composer.charOver, { count: chars.count - chars.max })}` : ''}
      </span>
    </span>
  )
}
