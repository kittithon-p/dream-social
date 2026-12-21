/**
 * Avatar initial for Thai and Latin names.
 *
 * `name.slice(0, 1)` is wrong for Thai: names often start with a leading vowel (เ แ โ ใ ไ) that is not the
 * first consonant ("เจ้าของ" → "เ"), and slicing UTF-16 code units can split grapheme clusters. We walk
 * grapheme clusters with Intl.Segmenter, skip Thai leading vowels, and return the first cluster that starts
 * with a letter or digit, stripped of combining marks (tone marks, above/below vowels).
 */
const THAI_LEADING_VOWELS = new Set(['\u0E40', '\u0E41', '\u0E42', '\u0E43', '\u0E44'])

const segmenter = typeof Intl !== 'undefined' && 'Segmenter' in Intl ? new Intl.Segmenter('th', { granularity: 'grapheme' }) : null

function graphemes(text: string): string[] {
  if (segmenter) return Array.from(segmenter.segment(text), (s) => s.segment)
  return Array.from(text)
}

export function avatarInitial(name: string, fallback = '?'): string {
  for (const cluster of graphemes(name.trim())) {
    const base = cluster.replace(/\p{M}+/gu, '')
    if (!base || THAI_LEADING_VOWELS.has(base)) continue
    if (/^[\p{L}\p{N}]/u.test(base)) return base.toLocaleUpperCase('en')
  }
  return fallback
}
