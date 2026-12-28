import { useEffect } from 'react'

import { registerUnsaved } from '@/lib/unsaved'

/** Asks before the page is left while `dirty`. `keptOn`: the path on which the form stays although the query changes. */
export function useUnsaved(dirty: boolean, keptOn?: string): void {
  useEffect(() => (dirty ? registerUnsaved({ keptOn }) : undefined), [dirty, keptOn])
}
