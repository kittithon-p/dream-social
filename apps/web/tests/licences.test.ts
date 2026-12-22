import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { describe, expect, it } from 'vitest'

import { notices, problems, productionPackages } from '../scripts/notices.mjs'

const lock = JSON.parse(readFileSync(join(__dirname, '..', 'package-lock.json'), 'utf8'))

describe('third-party licences', () => {
  it('only ships dependencies with an allowed licence', () => {
    expect(problems(productionPackages(lock))).toEqual([])
  })

  it('refuses copyleft and unstated licences', () => {
    const bad = [
      { path: 'node_modules/a', name: 'a', version: '1', licence: 'GPL-3.0-only' },
      { path: 'node_modules/b', name: 'b', version: '1', licence: 'LGPL-3.0-or-later' },
      { path: 'node_modules/c', name: 'c', version: '1', licence: '' },
    ]
    expect(problems(bad)).toHaveLength(3)
    expect(problems([{ path: 'x', name: 'x', version: '1', licence: 'MIT OR GPL-3.0-only' }])).toEqual([])
  })

  it('carries the licence of the project into the image', () => {
    for (const file of ['LICENSE.md', 'NOTICE']) {
      expect(readFileSync(join(__dirname, '../licenses', file), 'utf8'), `apps/web/licenses/${file} is out of date: run make notices`).toBe(
        readFileSync(join(__dirname, '../../..', file), 'utf8'),
      )
    }
  })

  it('writes the font and libvips notices', () => {
    const text = notices(lock)
    for (const part of ['libvips (LGPL-3.0-or-later)', 'SIL Open Font License', 'IBMPlexSansThai', 'next ']) expect(text).toContain(part)
  })
})
