import type { AppLocale } from '@/lib/i18n'

/** Cookie remembering the language chosen before signing in. Not sensitive; readable by the page. */
export const LOCALE_COOKIE = 'ds_locale'

/**
 * Language for a visitor without a saved preference: the explicit choice, else the browser's most preferred
 * supported language. Other languages get English; with no hint at all the product default (Thai) applies.
 */
export function pickLocale(cookie: string | null | undefined, acceptLanguage: string | null | undefined): AppLocale {
  if (cookie === 'th' || cookie === 'en') return cookie
  const tags = (acceptLanguage ?? '')
    .split(',')
    .map((part) => {
      const [tag = '', ...params] = part.trim().split(';')
      const q = params.map((param) => param.trim()).find((param) => param.startsWith('q='))
      return { language: tag.split('-')[0]?.toLowerCase() ?? '', q: q ? Number(q.slice(2)) : 1 }
    })
    .filter((entry) => entry.language && entry.language !== '*' && entry.q > 0)
    .sort((a, b) => b.q - a.q)
  const known = tags.find((entry) => entry.language === 'th' || entry.language === 'en')
  if (known) return known.language as AppLocale
  return tags.length > 0 ? 'en' : 'th'
}
