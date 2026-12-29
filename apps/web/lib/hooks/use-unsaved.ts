import { useEffect } from 'react'

import { registerUnsaved, type UnsavedForm } from '@/lib/unsaved'

/** Asks before the page is left while `dirty`. */
export function useUnsaved(dirty: boolean, { keptOn, ofUser, codes }: UnsavedForm = {}): void {
  useEffect(() => (dirty ? registerUnsaved({ keptOn, ofUser, codes }) : undefined), [dirty, keptOn, ofUser, codes])
}
