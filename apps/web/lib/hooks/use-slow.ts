'use client'

import { useEffect, useRef, useState } from 'react'

/** A wait shorter than this is not worth announcing: the announcement would be gone before it is read. */
export const SLOW_AFTER = 400
/** What was announced stays this long, so that it never only flashes. */
const HOLD = 300

/**
 * True once something has been pending for `after` milliseconds, and then for at least 300. It decides
 * only what is said about a wait. What locks a control follows the real state.
 */
export function useSlow(pending: boolean, after = SLOW_AFTER): boolean {
  const [shown, setShown] = useState(false)
  const since = useRef(0)
  useEffect(() => {
    if (pending) {
      if (shown) return
      const timer = setTimeout(() => {
        since.current = Date.now()
        setShown(true)
      }, after)
      return () => clearTimeout(timer)
    }
    if (!shown) return
    const timer = setTimeout(() => setShown(false), Math.max(0, HOLD - (Date.now() - since.current)))
    return () => clearTimeout(timer)
  }, [pending, shown, after])
  return shown
}
