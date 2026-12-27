import { describe, expect, it } from 'vitest'

import { holdsWork } from '@/lib/hooks/use-keep-typed'

describe('a dialog someone has typed in', () => {
  it('counts text, choices and files as work, but not a search', () => {
    expect(holdsWork({ tagName: 'TEXTAREA' })).toBe(true)
    expect(holdsWork({ tagName: 'INPUT', type: 'text' })).toBe(true)
    expect(holdsWork({ tagName: 'SELECT' })).toBe(true)
    expect(holdsWork({ tagName: 'INPUT', type: 'search' })).toBe(false)
    expect(holdsWork({ tagName: 'DIV' })).toBe(false)
    expect(holdsWork(null)).toBe(false)
  })
})
