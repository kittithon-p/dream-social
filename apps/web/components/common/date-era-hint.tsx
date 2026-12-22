'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { formatPlainDate, isBuddhistEraInput } from '@/lib/datetime'

/**
 * Native date inputs take Gregorian years. In the Thai UI, spell out what the box means in พ.ศ.; in any language,
 * flag a Buddhist year typed into it.
 */
export function DateEraHint({ value, className }: { value: string; className?: string }) {
  const { dict, t, locale } = useI18n()
  if (isBuddhistEraInput(value)) {
    return (
      <span role="alert" className="block text-xs text-destructive">
        {dict.dates.buddhistYear}
      </span>
    )
  }
  if (locale !== 'th' || !value) return null
  return <span className={className ?? 'block text-xs text-muted-foreground'}>{t(dict.dates.eraHint, { date: formatPlainDate(value, locale, 'long-date') })}</span>
}
