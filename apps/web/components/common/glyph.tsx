import { createElement } from 'react'

import type { LucideIcon } from '@/lib/icons/map'

/** Draws an icon chosen at run time from lib/icons/map.ts. Decorative: the text beside it says the same. */
export function Glyph({ icon, className }: { icon: LucideIcon; className?: string }) {
  return createElement(icon, { className, 'aria-hidden': true })
}
