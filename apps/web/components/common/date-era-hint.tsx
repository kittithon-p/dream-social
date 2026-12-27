'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { formatPlainDate, type DateTimeStyle } from '@/lib/datetime'
import { intlLocale } from '@/lib/i18n'

/** Date fields show Gregorian years. In a language with another calendar (Thai), this says the same day in that one. */
export function DateEraHint({ value, style = 'long-date' }: { value: string; style?: DateTimeStyle }) {
  const { dict, t, locale } = useI18n()
  if (!value || new Intl.DateTimeFormat(intlLocale(locale)).resolvedOptions().calendar === 'gregory') return null
  return <span className="block text-xs text-muted-foreground">{t(dict.dates.eraHint, { date: formatPlainDate(value.length === 7 ? `${value}-01` : value, locale, style) })}</span>
}
