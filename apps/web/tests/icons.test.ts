import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

import { statusIcon } from '@/lib/icons/map'
import { PLATFORM_LOGOS } from '@/lib/icons/platform-logos'

const ROOT = join(__dirname, '..')
const files = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    return statSync(path).isDirectory() ? files(path) : path.endsWith('.tsx') ? [path] : []
  })

/** The opening tag starting at `from`, skipping over braces so that arrows inside them do not end it. */
function openingTag(source: string, from: number): string {
  let depth = 0
  for (let i = from; i < source.length; i++) {
    if (source[i] === '{') depth++
    else if (source[i] === '}') depth--
    else if (source[i] === '>' && depth === 0) return source.slice(from, i + 1)
  }
  return source.slice(from)
}

describe('icon-only controls', () => {
  it('always have a name for screen readers', () => {
    const unnamed: string[] = []
    let seen = 0
    for (const file of [...files(join(ROOT, 'components')), ...files(join(ROOT, 'app'))]) {
      const source = readFileSync(file, 'utf8')
      for (const match of source.matchAll(/<(Button|IconButton|IconLink|button)\b/g)) {
        const tag = openingTag(source, match.index)
        const iconOnly = match[1]!.startsWith('Icon') || /size="icon/.test(tag)
        if (!iconOnly || file.endsWith('icon-button.tsx') || file.includes('/components/ui/')) continue
        seen++
        const named = match[1]!.startsWith('Icon') ? /\blabel=/.test(tag) : /aria-label=|\{\.\.\./.test(tag)
        if (!named) unnamed.push(`${file.slice(ROOT.length + 1)}: ${tag.slice(0, 80)}`)
      }
    }
    expect(seen).toBeGreaterThan(20)
    expect(unnamed).toEqual([])
  })
})

describe('icon map', () => {
  it('gives one icon to one state, whatever its spelling', () => {
    expect(statusIcon('FAILED')).toBe(statusIcon('failed'))
    expect(statusIcon('succeeded')).toBe(statusIcon('active'))
    for (const status of ['DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'SCHEDULED', 'QUEUED', 'PROCESSING', 'PUBLISHED', 'PARTIALLY_PUBLISHED', 'FAILED', 'UNKNOWN', 'CANCELLED', 'EXPIRED', 'PAUSED', 'needs_reconnect', 'rate_limited']) {
      expect(statusIcon(status), status).not.toBe(statusIcon('no-such-status'))
    }
  })

  it('keeps logo paths as plain path data', () => {
    for (const [name, logo] of Object.entries(PLATFORM_LOGOS)) expect(logo.path, name).toMatch(/^[MmLlHhVvCcSsQqTtAaZz0-9 .,-]+$/)
  })
})
