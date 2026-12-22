import { readFileSync } from 'node:fs'

import { describe, expect, it } from 'vitest'

const view = readFileSync(new URL('../components/calendar/calendar-view.tsx', import.meta.url), 'utf8')
const css = readFileSync(new URL('../components/calendar/calendar.css', import.meta.url), 'utf8')

describe('calendar', () => {
  // The library's own hints are English ("This week", "list view"): each must be given ours.
  it.each(['todayHint', 'prevHint', 'nextHint', 'viewHint', 'closeHint'])('sets %s', (option) => {
    expect(view).toMatch(new RegExp(`\\b${option}=`))
  })

  it('does not draw the chosen view in the sidebar colour, which the button text cannot be read on in dark mode', () => {
    expect(css).not.toMatch(/--fc-classic-button-strong[^;]*--sidebar/)
  })
})
