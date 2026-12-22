import registry from '@/i18n/registry.json'

/**
 * The one list of interface languages (apps/web/i18n/registry.json, shared with the server). Adding a language
 * means adding an entry there and a messages/<code>.json file.
 */
export interface LocaleInfo {
  code: string
  /** Name in its own language, for the picker. */
  name: string
  dir: 'ltr' | 'rtl'
  fallback: string
  /** BCP 47 tag used with Intl (calendar and numbering system included). */
  intl: string
  /** FullCalendar locale id. */
  calendar: string
}

export const SOURCE_LOCALE = 'en'

export const LOCALES = registry as readonly LocaleInfo[]

export function localeInfo(code: string | null | undefined): LocaleInfo {
  return LOCALES.find((entry) => entry.code === code) ?? (LOCALES.find((entry) => entry.code === SOURCE_LOCALE) as LocaleInfo)
}

export function isLocaleCode(code: string | null | undefined): code is string {
  return LOCALES.some((entry) => entry.code === code)
}

function maximize(tag: string): { language: string; script: string } | null {
  try {
    const locale = new Intl.Locale(tag).maximize()
    return { language: locale.language, script: locale.script ?? '' }
  } catch {
    return null
  }
}

/** The registry language that best serves a BCP 47 tag: same language and script (zh-CN → zh-Hans, pt → pt-BR). */
export function matchLocale(tag: string, locales: readonly LocaleInfo[] = LOCALES): string | null {
  const exact = locales.find((entry) => entry.code.toLowerCase() === tag.toLowerCase())
  if (exact) return exact.code
  const wanted = maximize(tag)
  if (!wanted) return null
  const match = locales.find((entry) => {
    const have = maximize(entry.code)
    return have?.language === wanted.language && have.script === wanted.script
  })
  return match?.code ?? null
}
