import { useEffect, useState } from 'react'

import { clearPrefill, readPrefill, type ComposerPrefill } from '@/lib/pages/prefill'

import { useTakenOver } from './use-taken-over'

/**
 * Gives a new post what another page handed over, once: a later new post starts blank. Only the browser knows it, so on a
 * page the server drew it comes right after React has taken the page over. Read any earlier, the page would not be the one
 * the server drew, and React would throw it away and draw it again.
 */
export function usePrefill(apply: (prefill: ComposerPrefill) => void): void {
  const takenOver = useTakenOver()
  const [read, setRead] = useState(false)
  // While drawing, not after it: a composer opened by a click has the text in its first picture.
  if (takenOver && !read) {
    setRead(true)
    const prefill = readPrefill()
    if (prefill) apply(prefill)
  }
  useEffect(() => {
    if (takenOver) clearPrefill()
  }, [takenOver])
}
