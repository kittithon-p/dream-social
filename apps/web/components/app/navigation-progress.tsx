'use client'

import { usePathname, useSearchParams } from 'next/navigation'
import { useEffect, useSyncExternalStore } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { useSlow } from '@/lib/hooks/use-slow'
import { isNavigating, navigationEnded, watchNavigation } from '@/lib/navigation-pending'

/** No address takes this long; past it the bar would only claim a wait that no longer exists. */
const GIVE_UP_AFTER = 30_000

/** A thin line at the top while a move to another page takes long enough to look as if nothing happened. */
export function NavigationProgress() {
  const { dict } = useI18n()
  const path = usePathname()
  const search = useSearchParams().toString()
  const pending = useSyncExternalStore(watchNavigation, isNavigating, () => false)
  useEffect(() => navigationEnded(), [path, search])
  useEffect(() => {
    if (!pending) return
    const timer = setTimeout(navigationEnded, GIVE_UP_AFTER)
    return () => clearTimeout(timer)
  }, [pending])
  const slow = useSlow(pending)
  if (!slow) return null
  return (
    <div role="progressbar" aria-label={dict.common.loading} className="fixed inset-x-0 top-0 z-[100] h-0.5 overflow-hidden bg-primary/20">
      <div className="h-full w-full bg-primary motion-safe:w-1/3 motion-safe:animate-[ds-progress_1s_ease-in-out_infinite]" />
    </div>
  )
}
