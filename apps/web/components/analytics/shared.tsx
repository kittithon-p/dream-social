'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { intlLocale } from '@/lib/i18n'
import { providerLabel } from '@/lib/composer/capabilities'

/** Numbers in the interface language; unknown values are N/A, never 0. */
export function useNumbers() {
  const { dict, locale } = useI18n()
  const intl = intlLocale(locale)
  const na = dict.analyticsPage.notAvailable
  return {
    count: (value: number | null | undefined) => (value === null || value === undefined ? na : new Intl.NumberFormat(intl).format(value)),
    percent: (value: number | null) => (value === null ? na : new Intl.NumberFormat(intl, { style: 'percent', signDisplay: 'exceptZero', maximumFractionDigits: 1 }).format(value)),
    usd: (value: number | null) => (value === null ? na : new Intl.NumberFormat(intl, { style: 'currency', currency: 'USD', maximumFractionDigits: 3 }).format(value)),
  }
}

export function Excluded({ providers }: { providers: string[] }) {
  const { dict, t, locale } = useI18n()
  if (providers.length === 0) return null
  const names = new Intl.ListFormat(intlLocale(locale)).format(providers.map((p) => providerLabel(p, dict)))
  // WebKit isolates the names of a list in a right-to-left language, Node does not; the server's text is kept.
  return <p className="rounded-md border border-border bg-muted/50 px-3 py-2 text-sm text-muted-foreground" suppressHydrationWarning>{t(dict.analyticsPage.excluded, { platforms: names })}</p>
}

export function DataTable({ label, head, children }: { label: string; head: string[]; children: React.ReactNode }) {
  return (
    <div className="overflow-x-auto rounded-lg border border-border bg-card">
      <table className="w-full text-sm" aria-label={label}>
        <thead>
          <tr className="border-b border-border">
            {head.map((title, index) => (
              <th key={title} scope="col" className={index === 0 ? 'px-3 py-2 text-start font-medium' : 'px-3 py-2 text-end font-medium whitespace-nowrap'}>
                {title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="[&_td]:px-3 [&_td]:py-2 [&_td]:text-end [&_th]:px-3 [&_th]:py-2 [&_th]:text-start [&_th]:font-normal [&_tr]:border-b [&_tr]:border-border [&_tr:last-child]:border-0">{children}</tbody>
      </table>
    </div>
  )
}
