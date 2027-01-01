import { useEffect, useState, type RefObject } from 'react'

import { watchLeaving } from '@/lib/unsaved'

/**
 * True once the component was left: the person agreed to go or followed a link to another page, or the component is
 * gone. An answer that comes late must not take the person away from where they chose to be.
 */
export function useLeft(): RefObject<boolean> {
  const [left] = useState(watchLeaving)
  useEffect(() => left.stand(), [left])
  return left
}
