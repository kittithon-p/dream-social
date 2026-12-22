import { DEFAULT_BRANDING } from '@/lib/branding'
import type { Dictionary } from '@/lib/i18n'

import { PSEUDO_LOCALES, SOURCE_LOCALE } from './registry'

type Tree = { [key: string]: unknown }

const isTree = (value: unknown): value is Tree => typeof value === 'object' && value !== null && !Array.isArray(value)

/** English with a translation laid over it; absent or empty texts keep the English. */
export function mergeMessages(base: unknown, own: unknown): unknown {
  if (isTree(base)) {
    const source = isTree(own) ? own : {}
    return Object.fromEntries(Object.entries(base).map(([key, value]) => [key, mergeMessages(value, source[key])]))
  }
  if (Array.isArray(base)) return Array.isArray(own) && own.length > 0 ? own : base
  return typeof own === 'string' && own !== '' ? own : base
}

const ACCENTS: Record<string, string> = { a: 'á', e: 'é', i: 'í', o: 'ó', u: 'ú', A: 'Á', E: 'É', I: 'Í', O: 'Ó', U: 'Ú', c: 'ç', n: 'ñ', y: 'ý' }

/** Accents and lengthens text outside {placeholders}; plural and select bodies are left as they are. */
export function pseudoText(text: string): string {
  let depth = 0
  let out = ''
  let letters = 0
  for (const char of text) {
    if (char === '{') depth += 1
    if (depth === 0 && ACCENTS[char]) letters += 1
    out += depth === 0 ? (ACCENTS[char] ?? char) : char
    if (char === '}') depth -= 1
  }
  return `[${out}${'~'.repeat(Math.ceil(letters / 2))}]`
}

function mapStrings(value: unknown, fn: (text: string) => string): unknown {
  if (typeof value === 'string') return fn(value)
  if (Array.isArray(value)) return value.map((item) => mapStrings(item, fn))
  if (isTree(value)) return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, mapStrings(item, fn)]))
  return value
}

/** Loads only the English source and the requested language. */
export async function loadDictionary(code: string, appName: string = DEFAULT_BRANDING.name): Promise<Dictionary> {
  const source = (await import('@/i18n/messages/en.json')).default
  let messages: unknown = source
  if (PSEUDO_LOCALES.some((entry) => entry.code === code)) messages = mapStrings(source, pseudoText)
  else if (code !== SOURCE_LOCALE) {
    const own = await import(`@/i18n/messages/${code}.json`).then((module: { default: unknown }) => module.default, () => ({}))
    messages = mergeMessages(source, own)
  }
  // Texts name the product as {app}.
  const dict = mapStrings(messages, (text) => text.replaceAll('{app}', () => appName)) as Dictionary
  return { ...dict, meta: { ...dict.meta, code } }
}
