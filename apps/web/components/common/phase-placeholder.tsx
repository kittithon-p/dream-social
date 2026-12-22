'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import type { Dictionary } from '@/lib/i18n'
import { CURRENT_PHASE, NAV_ITEMS, type NavKey } from '@/lib/navigation'
import { cn } from '@/lib/utils'

import { PageHeader } from './page-header'

type PlaceholderKey = keyof Dictionary['placeholders']

const PHASES = [1, 2, 3, 4, 5, 6, 7, 8] as const

/**
 * Honest empty state for navigation items whose feature arrives in a later phase.
 * Shows what the page will do and where it sits on the roadmap; never fake data.
 */
export function PhasePlaceholder({ navKey, contentKey }: { navKey: NavKey; contentKey: PlaceholderKey }) {
  const { dict, t } = useI18n()
  const item = NAV_ITEMS.find((entry) => entry.key === navKey)
  const phase = item?.phase ?? 2
  const content = dict.placeholders[contentKey]
  const Icon = item?.icon

  return (
    <div className="space-y-8">
      <PageHeader title={dict.nav.items[navKey]} description={content.description} eyebrow={t(dict.phase.availableIn, { phase })} />

      <section aria-labelledby="phase-planned" className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]">
        <div className="rounded-lg border border-dashed border-border bg-card p-6 sm:p-8">
          <div className="flex items-start gap-4">
            {Icon ? (
              <span className="flex size-10 shrink-0 items-center justify-center rounded-md bg-accent text-accent-foreground" aria-hidden>
                <Icon className="size-5" />
              </span>
            ) : null}
            <div className="min-w-0 space-y-1">
              <h2 id="phase-planned" className="text-lg font-semibold">
                {t(dict.phase.availableIn, { phase })}
              </h2>
              <p className="text-sm text-muted-foreground">{dict.phase.honestNote}</p>
            </div>
          </div>
          <h3 className="mt-8 text-sm font-medium text-foreground">{dict.phase.plannedTitle}</h3>
          <ul className="mt-3 grid gap-2.5 sm:grid-cols-2">
            {content.features.map((feature) => (
              <li key={feature} className="flex gap-2.5 text-sm text-muted-foreground">
                <span className="mt-2.5 size-1.5 shrink-0 rounded-full bg-primary/70" aria-hidden />
                <span>{feature}</span>
              </li>
            ))}
          </ul>
        </div>

        <aside aria-label={dict.phase.roadmapLabel} className="rounded-lg border border-border bg-card p-5">
          <p className="text-sm font-medium">{dict.phase.roadmapLabel}</p>
          <ol className="mt-4 space-y-1">
            {PHASES.map((step) => {
              const name = dict.phase.names[`p${step}` as keyof Dictionary['phase']['names']]
              const isCurrent = step === CURRENT_PHASE
              const isTarget = step === phase
              return (
                <li
                  key={step}
                  aria-current={isTarget ? 'step' : undefined}
                  className={cn(
                    'flex items-center gap-3 rounded-md px-2 py-1.5 text-sm',
                    isTarget ? 'bg-accent font-medium text-accent-foreground' : 'text-muted-foreground',
                  )}
                >
                  <span
                    className={cn(
                      'tabular flex size-6 shrink-0 items-center justify-center rounded-full border text-xs',
                      isCurrent ? 'border-primary bg-primary text-primary-foreground' : isTarget ? 'border-accent-foreground' : 'border-border',
                    )}
                    aria-hidden
                  >
                    {step}
                  </span>
                  <span className="min-w-0 flex-1 truncate">{name}</span>
                  {isCurrent ? <span className="text-xs text-primary">{dict.nav.roadmapCurrent.split(':')[0]}</span> : null}
                </li>
              )
            })}
          </ol>
        </aside>
      </section>
    </div>
  )
}
