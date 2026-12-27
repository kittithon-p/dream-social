import { describe, expect, it } from 'vitest'

import { holdsWork, isChoice } from '@/lib/hooks/use-keep-typed'

describe('a dialog someone has typed in', () => {
  it('counts text, choices and files as work, but not a search', () => {
    expect(holdsWork({ tagName: 'TEXTAREA' })).toBe(true)
    expect(holdsWork({ tagName: 'INPUT', type: 'text' })).toBe(true)
    expect(holdsWork({ tagName: 'SELECT' })).toBe(true)
    expect(holdsWork({ tagName: 'INPUT', type: 'search' })).toBe(false)
    expect(holdsWork({ tagName: 'DIV' })).toBe(false)
    expect(holdsWork(null)).toBe(false)
  })

  it('counts what is chosen with a click: tick boxes, days of a calendar, pictures', () => {
    const inside = (selector: string) => ({ closest: (wanted: string) => (wanted.includes(selector) ? {} : null) })
    for (const selector of ['[role="checkbox"]', '[role="switch"]', '[role="radio"]', '[data-choice]']) expect(isChoice(inside(selector)), selector).toBe(true)
    expect(isChoice({ closest: () => null })).toBe(false)
    expect(isChoice(null)).toBe(false)
  })
})
