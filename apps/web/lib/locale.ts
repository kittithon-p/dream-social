import { DEFAULT_LOCALE, isLocaleCode, matchLocale, type AppLocale } from '@/lib/i18n'

/** Cookie remembering the language chosen before signing in. Not sensitive; readable by the page. */
export const LOCALE_COOKIE = 'ds_locale'

/**
 * Language for a visitor without a saved preference: the explicit choice, else the browser's most preferred
 * language that the product offers, else English.
 */
export function pickLocale(cookie: string | null | undefined, acceptLanguage: string | null | undefined): AppLocale {
  if (isLocaleCode(cookie)) return cookie
  const tags = (acceptLanguage ?? '')
    .split(',')
    .map((part) => {
      const [tag = '', ...params] = part.trim().split(';')
      const q = params.map((param) => param.trim()).find((param) => param.startsWith('q='))
      return { tag: tag.trim(), q: q ? Number(q.slice(2)) : 1 }
    })
    .filter((entry) => entry.tag && entry.tag !== '*' && entry.q > 0)
    .sort((a, b) => b.q - a.q)
  for (const { tag } of tags) {
    const match = matchLocale(tag)
    if (match) return match
  }
  return DEFAULT_LOCALE
}
