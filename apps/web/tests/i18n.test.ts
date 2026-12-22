import { describe, expect, it } from 'vitest'

import { en } from '@/lib/i18n/en'
import { format, getDictionary, intlLocale, resolveLocale } from '@/lib/i18n'
import { th } from '@/lib/i18n/th'

type Tree = { [key: string]: unknown }

function leafPaths(node: unknown, prefix = ''): Map<string, unknown> {
  const out = new Map<string, unknown>()
  if (Array.isArray(node)) {
    out.set(prefix, node)
    return out
  }
  if (typeof node === 'object' && node !== null) {
    for (const [key, value] of Object.entries(node as Tree)) {
      for (const [path, leaf] of leafPaths(value, prefix ? `${prefix}.${key}` : key)) out.set(path, leaf)
    }
    return out
  }
  out.set(prefix, node)
  return out
}

function placeholders(value: string): string[] {
  return Array.from(value.matchAll(/\{(\w+)\}/g), (match) => match[1] ?? '').sort()
}

const thLeaves = leafPaths(th)
const enLeaves = leafPaths(en)

describe('dictionary completeness', () => {
  it('has exactly the same keys in th and en', () => {
    const missingInEn = [...thLeaves.keys()].filter((key) => !enLeaves.has(key))
    const extraInEn = [...enLeaves.keys()].filter((key) => !thLeaves.has(key))
    expect(missingInEn).toEqual([])
    expect(extraInEn).toEqual([])
  })

  it('has no empty strings', () => {
    for (const [path, value] of [...thLeaves, ...enLeaves]) {
      if (typeof value === 'string') expect(value.trim(), path).not.toBe('')
    }
  })

  it('uses the same placeholders in both languages', () => {
    for (const [path, value] of thLeaves) {
      const other = enLeaves.get(path)
      if (typeof value === 'string' && typeof other === 'string') {
        expect(placeholders(other), path).toEqual(placeholders(value))
      }
    }
  })

  it('keeps list lengths aligned', () => {
    for (const [path, value] of thLeaves) {
      const other = enLeaves.get(path)
      if (Array.isArray(value)) expect(Array.isArray(other) ? other.length : -1, path).toBe(value.length)
    }
  })

  it('actually contains Thai text in the Thai dictionary', () => {
    expect(th.nav.items.dashboard).toMatch(/[\u0E00-\u0E7F]/)
    expect(en.nav.items.dashboard).toBe('Dashboard')
  })
})

describe('locale helpers', () => {
  it('falls back to Thai', () => {
    expect(resolveLocale(undefined)).toBe('th')
    expect(resolveLocale('fr')).toBe('th')
    expect(resolveLocale('en')).toBe('en')
    expect(getDictionary('xx')).toBe(th)
  })

  it('formats placeholders and leaves unknown ones untouched', () => {
    expect(format('สวัสดี {name} ({count})', { name: 'Kitti', count: 3 })).toBe('สวัสดี Kitti (3)')
    expect(format('{missing} ok')).toBe('{missing} ok')
  })

  it('uses the Gregorian calendar for Thai formatting', () => {
    expect(intlLocale('th')).toBe('th-TH-u-ca-buddhist')
  })
})
