/**
 * Character counting per platform. Mirrors internal/posts/compose (limitFor, XWeighted, ThreadsCount, Graphemes,
 * MastodonCount) so the composer shows the same numbers the API enforces. The server preview stays authoritative.
 */

export type CountMethod = 'characters' | 'utf16' | 'utf16 (line break = 2)' | 'x_weighted' | 'threads' | 'graphemes' | 'mastodon'

export interface CharLimit {
  max: number
  method: CountMethod
}

const URL_PATTERN = /https?:\/\/[^\s]+/g
const COMBINING = /[\p{Mn}\p{Me}]/u

/** Unicode code points (what Go calls runes). */
export function countCodePoints(value: string): number {
  let count = 0
  for (const _char of value) count += 1
  return count
}

/** UTF-16 code units (LINE OA, TikTok). */
export function countUtf16(value: string): number {
  return value.length
}

/**
 * User-perceived characters: Thai vowels and tone marks above/below (Mn), enclosing marks, variation selectors,
 * emoji skin-tone modifiers and ZWJ sequences do not count separately (Bluesky).
 */
export function countGraphemes(value: string): number {
  let count = 0
  let previousZwj = false
  for (const char of value) {
    const cp = char.codePointAt(0) ?? 0
    if (COMBINING.test(char) || (cp >= 0xfe00 && cp <= 0xfe0f) || (cp >= 0x1f3fb && cp <= 0x1f3ff)) {
      previousZwj = false
      continue
    }
    if (cp === 0x200d) {
      previousZwj = true
      continue
    }
    if (!previousZwj) count += 1
    previousZwj = false
  }
  return count
}

function weightX(cp: number): number {
  if (cp <= 0x10ff) return 1
  if (cp >= 0x2000 && cp <= 0x200d) return 1
  if (cp >= 0x2010 && cp <= 0x201f) return 1
  if (cp >= 0x2032 && cp <= 0x2037) return 1
  return 2
}

/** twitter-text v3 weighting: Latin/Thai = 1, CJK/emoji = 2, every URL = 23. */
export function countXWeighted(value: string): number {
  let count = 0
  const rest = value.replace(URL_PATTERN, () => {
    count += 23
    return ''
  })
  for (const char of rest) count += weightX(char.codePointAt(0) ?? 0)
  return count
}

function utf8Length(cp: number): number {
  if (cp < 0x80) return 1
  if (cp < 0x800) return 2
  if (cp < 0x10000) return 3
  return 4
}

/** Threads: emoji weigh their UTF-8 byte length, everything else 1. */
export function countThreads(value: string): number {
  let count = 0
  for (const char of value) {
    const cp = char.codePointAt(0) ?? 0
    count += cp >= 0x1f000 || (cp >= 0x2600 && cp <= 0x27bf) ? utf8Length(cp) : 1
  }
  return count
}

/** Mastodon: characters with every URL as 23. */
export function countMastodon(value: string): number {
  let count = 0
  const rest = value.replace(URL_PATTERN, () => {
    count += 23
    return ''
  })
  return count + countCodePoints(rest)
}

/** How Buffer counts an Instagram caption: UTF-16 code units, and every line break as 2. */
function countBufferInstagram(value: string): number {
  return value.length + value.split('\n').length - 1
}

const COUNTERS: Record<CountMethod, (value: string) => number> = {
  characters: countCodePoints,
  utf16: countUtf16,
  'utf16 (line break = 2)': countBufferInstagram,
  x_weighted: countXWeighted,
  threads: countThreads,
  graphemes: countGraphemes,
  mastodon: countMastodon,
}

/** Caption limit and counting rule of a provider/format (docs/SOCIAL_API_MATRIX.md). */
export function limitFor(provider: string, format: string): CharLimit {
  switch (provider) {
    case 'facebook':
      return { max: 63206, method: 'characters' }
    case 'instagram':
      return { max: 2200, method: 'characters' }
    case 'buffer_ig':
      return { max: 2200, method: 'utf16 (line break = 2)' }
    case 'threads':
      return { max: 500, method: 'threads' }
    case 'x':
      return { max: 280, method: 'x_weighted' }
    case 'tiktok':
      return format === 'feed' || format === 'carousel' ? { max: 4000, method: 'utf16' } : { max: 2200, method: 'utf16' }
    case 'youtube':
      return { max: 5000, method: 'characters' }
    case 'linkedin':
      return { max: 3000, method: 'characters' }
    case 'pinterest':
      return { max: 800, method: 'characters' }
    case 'line_oa':
      return { max: 5000, method: 'utf16' }
    case 'google_business':
      return { max: 1500, method: 'characters' }
    case 'bluesky':
      return { max: 300, method: 'graphemes' }
    case 'mastodon':
      return { max: 500, method: 'mastodon' }
    default:
      return { max: 5000, method: 'characters' }
  }
}

export function countFor(method: CountMethod, value: string): number {
  return COUNTERS[method](value)
}

export interface CharCount {
  count: number
  max: number
  method: CountMethod
  remaining: number
  over: boolean
}

export function countCaption(provider: string, format: string, caption: string): CharCount {
  const limit = limitFor(provider, format)
  const count = countFor(limit.method, caption)
  return { count, max: limit.max, method: limit.method, remaining: limit.max - count, over: count > limit.max }
}
