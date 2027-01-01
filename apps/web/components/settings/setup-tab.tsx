'use client'

import { useQuery } from '@tanstack/react-query'

import { PlatformIcon } from '@/components/common/platform-icon'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { ToneBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { unreadable } from '@/lib/api/query-state'
import { setupApi } from '@/lib/api/setup'
import { providerLabel } from '@/lib/composer/capabilities'

const TONE: Record<string, 'success' | 'warning' | 'danger' | 'muted'> = { ok: 'success', warning: 'warning', missing: 'danger', off: 'muted' }
const ICON: Record<string, string> = { ok: 'ready', warning: 'error', missing: 'failed', off: 'off' }

export function SetupTab() {
  const { dict } = useI18n()
  const copy = dict.setupPage
  const query = useQuery({ queryKey: ['operator', 'setup'], queryFn: setupApi.status })
  if (query.isPending) return <LoadingState rows={5} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  const items = copy.items as Record<string, string>
  const codes = copy.codes as Record<string, string>
  const states = copy.states as Record<string, string>
  return (
    <div className="max-w-3xl space-y-8">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">{copy.title}</h2>
        <p className="text-sm text-muted-foreground">{copy.intro}</p>
        <p className="text-sm">
          {copy.address}: <code dir="ltr" className="font-mono">{query.data.public_url}</code>
        </p>
      </div>
      <ul className="divide-y divide-border rounded-lg border border-border bg-card">
        {query.data.items.map((item) => (
          <li key={item.key} className="flex flex-wrap items-start gap-x-4 gap-y-2 px-4 py-3 text-sm">
            <div className="min-w-0 flex-1 basis-64 space-y-0.5">
              <p className="font-medium">{items[item.key] ?? item.key}</p>
              <p className="text-muted-foreground">{codes[item.key === 'storage' && item.code === 'not_configured' ? 'storage_not_configured' : item.code || 'ok'] ?? item.code}</p>
              {item.at ? (
                <p className="text-xs text-muted-foreground">
                  {copy.lastBackup}: <Time value={item.at} />
                </p>
              ) : null}
            </div>
            <ToneBadge tone={TONE[item.state] ?? 'muted'} status={ICON[item.state] ?? item.state}>
              {states[item.state] ?? item.state}
            </ToneBadge>
          </li>
        ))}
      </ul>
      <section aria-labelledby="setup-platforms" className="space-y-2">
        <h3 id="setup-platforms" className="font-semibold">
          {copy.platforms}
        </h3>
        <p className="text-sm text-muted-foreground">{copy.platformsNote}</p>
        <ul className="grid gap-2 sm:grid-cols-2">
          {query.data.platforms.map((platform) => (
            <li key={platform.provider} className="flex items-center gap-2 rounded-lg border border-border bg-card px-3 py-2 text-sm">
              <PlatformIcon provider={platform.provider} />
              <span className="min-w-0 flex-1 truncate">{providerLabel(platform.provider, dict)}</span>
              <span className={platform.configured ? 'text-xs' : 'text-xs text-muted-foreground'}>{platform.configured ? copy.configured : copy.notConfigured}</span>
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}
