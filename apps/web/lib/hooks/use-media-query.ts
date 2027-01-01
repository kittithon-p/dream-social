'use client'

import { useCallback, useSyncExternalStore } from 'react'

/**
 * Subscribes to a CSS media query without setState-in-effect. `serverValue` is used during SSR/hydration;
 * pass null to learn there that the answer is not known yet.
 */
export function useMediaQuery(query: string, serverValue?: boolean): boolean
export function useMediaQuery(query: string, serverValue: null): boolean | null
export function useMediaQuery(query: string, serverValue: boolean | null = true): boolean | null {
  const subscribe = useCallback(
    (onChange: () => void) => {
      const list = window.matchMedia(query)
      list.addEventListener('change', onChange)
      return () => list.removeEventListener('change', onChange)
    },
    [query],
  )
  return useSyncExternalStore<boolean | null>(
    subscribe,
    () => window.matchMedia(query).matches,
    () => serverValue,
  )
}
