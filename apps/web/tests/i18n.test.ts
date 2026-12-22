import { readdirSync, readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

import en from '@/i18n/messages/en.json'
import vectors from '@/i18n/format-vectors.json'
import { format, intlLocale, isLocaleCode, LOCALES, matchLocale, pickerLocales, resolveLocale } from '@/lib/i18n'
import { loadDictionary, mergeMessages, pseudoText } from '@/lib/i18n/load'
import { formatMessage, parseMessage, type MessageNode } from '@/lib/i18n/message'
import { searchLocales } from '@/lib/i18n/search'
import { pickLocale } from '@/lib/locale'

import { enDict, thDict } from './dicts'

const registry = LOCALES.filter((entry) => !entry.code.includes('X'))

function leaves(value: unknown, prefix = '', out = new Map<string, string>()): Map<string, string> {
  if (typeof value === 'string') out.set(prefix, value)
  else if (value && typeof value === 'object') for (const [key, item] of Object.entries(value)) leaves(item, prefix ? `${prefix}.${key}` : key, out)
  return out
}

/** Argument names and kinds of a message, and the plural branches it declares. */
function shape(source: string): { args: string[]; plurals: string[][] } {
  const args = new Set<string>()
  const plurals: string[][] = []
  const walk = (nodes: MessageNode[]) => {
    for (const node of nodes) {
      if (typeof node === 'string' || !('arg' in node)) continue
      args.add(node.arg)
      if ('cases' in node) {
        if (node.type === 'plural') plurals.push(Object.keys(node.cases))
        Object.values(node.cases).forEach(walk)
      }
    }
  }
  walk(parseMessage(source))
  return { args: [...args].sort(), plurals }
}

const source = leaves(en)

describe('translation files', () => {
  const files = readdirSync('i18n/messages').filter((name) => name.endsWith('.json')).map((name) => name.replace(/\.json$/, ''))

  it('match the registry', () => {
    for (const code of files) expect(registry.map((entry) => entry.code), `messages/${code}.json is not in the registry`).toContain(code)
    for (const entry of registry) if (entry.enabled) expect(files, `${entry.code} is enabled without a file`).toContain(entry.code)
  })

  it.each(files)('%s has only known keys, the same arguments and valid plurals', (code) => {
    const own = leaves(JSON.parse(readFileSync(`i18n/messages/${code}.json`, 'utf8')))
    const entry = registry.find((item) => item.code === code)
    const problems: string[] = []
    for (const [key, text] of own) {
      const original = source.get(key)
      if (original === undefined) {
        problems.push(`${key}: not in en.json`)
        continue
      }
      if (text === '') continue
      // Full ICU quoting is not supported: a doubled or quoting apostrophe would show up literally.
      if (text.includes("''") || text.includes("'{")) problems.push(`${key}: apostrophe quoting is not supported`)
      try {
        const mine = shape(text)
        const theirs = shape(original)
        if (mine.args.join() !== theirs.args.join()) problems.push(`${key}: arguments [${mine.args}] differ from [${theirs.args}]`)
        // "many" is only for figures such as millions in several languages, so it is optional.
        const required = new Intl.PluralRules(intlLocale(code)).resolvedOptions().pluralCategories.filter((category) => category !== 'many' || ['ru', 'ar'].includes(code))
        for (const cases of mine.plurals) {
          const missing = required.filter((category) => !cases.includes(category))
          if (missing.length > 0) problems.push(`${key}: missing plural forms ${missing}`)
        }
      } catch (error) {
        problems.push(`${key}: ${(error as Error).message}`)
      }
    }
    if (entry?.status === 'complete') for (const key of source.keys()) if (!own.get(key)) problems.push(`${key}: missing`)
    expect(problems).toEqual([])
  })
})

describe('message format', () => {
  it.each(vectors)('$locale: $template', ({ template, locale, params, expected }) => {
    expect(formatMessage(template, params as Record<string, string | number>, intlLocale(locale))).toBe(expected)
  })

  it('rejects broken messages and shows them as written at run time', () => {
    expect(() => parseMessage('{n, plural, one {x}}')).toThrow()
    expect(() => parseMessage('open {')).toThrow()
    expect(formatMessage('open {', {}, 'en')).toBe('open {')
  })

  it('formats with the plural rules of the given language', () => {
    expect(format(enDict.common.brandCount, { count: 1 }, 'en')).toBe('1 brand')
    expect(format(enDict.common.brandCount, { count: 2 }, 'en')).toBe('2 brands')
  })
})

describe('locales', () => {
  it('matches browser languages by language and script', () => {
    expect(matchLocale('en-US')).toBe('en')
    expect(matchLocale('th-TH')).toBe('th')
    const all = registry
    expect(matchLocale('zh-CN', all)).toBe('zh-Hans')
    expect(matchLocale('zh-TW', all)).toBeNull()
    expect(matchLocale('pt', all)).toBe('pt-BR')
    expect(matchLocale('pt-PT', all)).toBe('pt-BR')
    expect(matchLocale('not a tag', all)).toBeNull()
    expect(resolveLocale('xx')).toBe('en')
  })

  it('never offers or accepts a language that is not enabled', () => {
    const disabled = registry.filter((entry) => !entry.enabled)
    expect(disabled.length).toBeGreaterThan(0)
    for (const entry of disabled) {
      expect(isLocaleCode(entry.code), entry.code).toBe(false)
      expect(matchLocale(entry.code), entry.code).toBeNull()
      expect(pickLocale(entry.code, `${entry.code},th;q=0.5`), entry.code).toBe('th')
      expect(pickerLocales().map((item) => item.code)).not.toContain(entry.code)
    }
  })

  it('keeps the Buddhist year for Thai only', () => {
    for (const entry of registry) {
      const calendar = new Intl.DateTimeFormat(entry.intl).resolvedOptions().calendar
      expect(calendar, entry.code).toBe(entry.code === 'th' ? 'buddhist' : 'gregory')
    }
  })

  it('loads a language over English and treats empty text as missing', async () => {
    expect(mergeMessages({ a: 'A', b: 'B', c: ['x'] }, { a: '', b: 'ข', d: 'extra', c: [] })).toEqual({ a: 'A', b: 'ข', c: ['x'] })
    expect((await loadDictionary('th')).meta.code).toBe('th')
    expect((await loadDictionary('fr')).common.save).toBe(enDict.common.save)
    expect((await loadDictionary('en-XA')).common.save).toMatch(/^\[.*~\]$/)
    expect(pseudoText('Hi {name}')).toBe('[Hí {name}~]')
    expect(thDict.common.save).not.toBe(enDict.common.save)
  })

  it('searches by own name, code and translated name', () => {
    expect(searchLocales(registry, 'deutsch', 'en').map((entry) => entry.code)).toEqual(['de'])
    expect(searchLocales(registry, 'japan', 'en').map((entry) => entry.code)).toEqual(['ja'])
  })
})
