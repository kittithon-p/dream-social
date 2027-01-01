'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { useViewerTimeZone } from '@/components/app/app-context'
import { formatDateTime, formatRelative, isoOrUndefined, type DateTimeStyle } from '@/lib/datetime'

interface TimeProps {
  value: string | null | undefined
  style?: DateTimeStyle
  relative?: boolean
  className?: string
}

/** Renders an RFC 3339 timestamp in the viewer's time zone with a machine-readable <time>. */
export function Time({ value, style = 'datetime', relative = false, className }: TimeProps) {
  const { locale, dict } = useI18n()
  const timeZone = useViewerTimeZone()
  if (!value) return <span className={className}>{dict.common.dash}</span>
  const absolute = formatDateTime(value, { locale, timeZone, style })
  return (
    // "47 seconds ago" on the server is "48 seconds ago" a moment later in the browser; the text of the time alone may differ.
    <time dateTime={isoOrUndefined(value)} title={relative ? absolute : undefined} className={className} suppressHydrationWarning>
      {relative ? formatRelative(value, locale) : absolute}
    </time>
  )
}

/** A sentence with a time in it, given as `{date}` or `{time}`. Languages put it in front, at the end or in the middle. */
export function TimeIn({ text, ...time }: { text: string } & TimeProps) {
  const [before, after = ''] = text.split(/\{(?:date|time)\}/)
  return (
    <>
      {before}
      <Time {...time} />
      {after}
    </>
  )
}
