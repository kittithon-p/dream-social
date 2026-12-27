'use client'

import { notifyManager, useQueryClient } from '@tanstack/react-query'
import { CloudOff } from 'lucide-react'
import { useCallback, useSyncExternalStore } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { isStale } from '@/lib/api/query-state'

/** The notice stays under the top bar while the page scrolls; whatever sticks there too starts below it. */
function reserveHeight(notice: HTMLDivElement | null) {
  if (!notice) return
  const root = document.documentElement.style
  const observer = new ResizeObserver(() => root.setProperty('--below-bar', `calc(4rem + ${notice.offsetHeight}px)`))
  observer.observe(notice)
  return () => {
    observer.disconnect()
    root.removeProperty('--below-bar')
  }
}

/** Says that a refresh failed. The pages keep showing the last answer meanwhile, so nothing being typed is lost. */
export function StaleNotice() {
  const { dict } = useI18n()
  const queryClient = useQueryClient()
  const cache = queryClient.getQueryCache()
  const subscribe = useCallback((onChange: () => void) => cache.subscribe(notifyManager.batchCalls(onChange)), [cache])
  const stale = useSyncExternalStore(
    subscribe,
    () => cache.getAll().some((query) => query.isActive() && isStale(query.state)),
    () => false,
  )
  return (
    <div role="status" className="sticky top-16 z-20">
      {stale ? (
        <div ref={reserveHeight} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-warning/30 bg-warning-subtle px-4 py-2 text-sm text-warning-subtle-foreground sm:px-6 lg:px-8">
          <CloudOff className="size-4 shrink-0" aria-hidden />
          <p className="min-w-0 flex-1 basis-60">{dict.states.stale}</p>
          <button
            type="button"
            className="font-medium underline underline-offset-2"
            onClick={() => void queryClient.refetchQueries({ type: 'active', predicate: (query) => isStale(query.state) })}
          >
            {dict.common.retry}
          </button>
        </div>
      ) : null}
    </div>
  )
}
