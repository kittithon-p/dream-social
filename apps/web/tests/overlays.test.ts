import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { describe, expect, it } from 'vitest'

/** How long a part takes to close, from its classes; tw-animate-css takes 150 ms when nothing is said. */
const closing = (classes: string) => Number(/data-\[state=closed\]:duration-(\d+)/.exec(classes)?.[1] ?? /(?:^|\s)duration-(\d+)/.exec(classes)?.[1] ?? 150)

describe('dialogs', () => {
  // Radix mounts the overlay and the content separately. Opened again after the overlay is gone but before the content is,
  // the new overlay would lie on top of the old content and nothing in the dialog could be clicked.
  it.each(['dialog', 'alert-dialog', 'sheet'])('closes the overlay and the content of a %s at the same moment', (name) => {
    const source = readFileSync(join(import.meta.dirname, '../components/ui', `${name}.tsx`), 'utf8')
    const parts = [...source.matchAll(/"([^"\n]*\bz-50\b[^"\n]*data-\[state=closed\]:animate-out[^"\n]*)"/g)].map((match) => closing(match[1]!))
    expect(parts).toHaveLength(2)
    expect(parts[0]).toBe(parts[1])
  })
})
