'use client'

import { PlatformIcon } from '@/components/common/platform-icon'
import { useI18n } from '@/components/providers/i18n-provider'
import type { CapabilityMatrix } from '@/lib/api/content-schemas'
import { capabilityReason, providerLabel } from '@/lib/composer/capabilities'
import { formatPlainDate } from '@/lib/datetime'

export function CapabilityTable({ matrix }: { matrix: CapabilityMatrix }) {
  const { dict, t, locale } = useI18n()
  const copy = dict.socialAccounts
  const keys = matrix.capability_keys.filter((key) => key in copy.capabilityKeys)
  const keyLabels = copy.capabilityKeys as Record<string, string>
  return (
    <details className="rounded-lg border border-border bg-card p-4">
      <summary className="cursor-pointer font-semibold">{copy.capabilityTitle}</summary>
      <p className="mt-2 text-xs text-muted-foreground" suppressHydrationWarning>{t(copy.capabilityNote, { date: formatPlainDate(matrix.verified_at, locale) })}</p>
      <div className="mt-3 overflow-x-auto">
        <table className="w-full min-w-[36rem] text-start text-xs">
          <thead>
            <tr className="border-b border-border">
              <th scope="col" className="py-2 pe-3">
                {copy.columns.account}
              </th>
              {keys.map((key) => (
                <th key={key} scope="col" className="py-2 pe-3 font-medium">
                  {keyLabels[key]}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {Object.entries(matrix.platforms).map(([provider, platform]) => (
              <tr key={provider} className="border-b border-border last:border-0">
                <th scope="row" className="py-2 pe-3 font-medium">
                  <span className="inline-flex items-center gap-1.5">
                    <PlatformIcon provider={provider} />
                    {(dict.providerNames as Record<string, string>)[provider] || platform.display_name || providerLabel(provider, dict)}
                  </span>
                </th>
                {keys.map((key) => {
                  const capability = platform.capabilities[key]
                  return (
                    <td key={key} className="py-2 pe-3" title={capabilityReason(provider, key, dict) ?? undefined}>
                      {copy.capabilityStatuses[capability?.status ?? 'unverified']}
                    </td>
                  )
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </details>
  )
}
