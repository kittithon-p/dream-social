import registry from '@/i18n/registry.json'

/**
 * The one list of interface languages (apps/web/i18n/registry.json, also read by the server). Adding a language
 * means adding an entry there and a messages/<code>.json file; no code changes.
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
  /** Offered to users. */
  enabled: boolean
  /** complete: every key (checked by tests); partial: English fills the gaps; machine: not yet checked by a person. */
  status: 'complete' | 'partial' | 'machine'
}

export const SOURCE_LOCALE = 'en'

/** Generated from English for testing long text and right-to-left layout; never offered in production. */
export const PSEUDO_LOCALES: readonly LocaleInfo[] = [
  { code: 'en-XA', name: '[Pseudo long]', dir: 'ltr', fallback: 'en', intl: 'en-GB', calendar: 'en-gb', enabled: true, status: 'partial' },
  { code: 'ar-XB', name: '[Pseudo RTL]', dir: 'rtl', fallback: 'en', intl: 'en-GB', calendar: 'en-gb', enabled: true, status: 'partial' },
]

const REAL = registry as readonly LocaleInfo[]
export const LOCALES: readonly LocaleInfo[] = process.env.NODE_ENV === 'production' ? REAL : [...REAL, ...PSEUDO_LOCALES]

export function localeInfo(code: string | null | undefined): LocaleInfo {
  return LOCALES.find((entry) => entry.code === code) ?? (LOCALES.find((entry) => entry.code === SOURCE_LOCALE) as LocaleInfo)
}

/** A language users can have: in the registry and enabled. */
export function isLocaleCode(code: string | null | undefined): code is string {
  return LOCALES.some((entry) => entry.code === code && entry.enabled)
}

export function pickerLocales(): readonly LocaleInfo[] {
  return LOCALES.filter((entry) => entry.enabled)
}

function maximize(tag: string): { language: string; script: string } | null {
  try {
    const locale = new Intl.Locale(tag).maximize()
    return { language: locale.language, script: locale.script ?? '' }
  } catch {
    return null
  }
}

/** The language that best serves a BCP 47 tag: same language and script (zh-CN → zh-Hans, pt → pt-BR). */
export function matchLocale(tag: string, locales: readonly LocaleInfo[] = REAL.filter((entry) => entry.enabled)): string | null {
  const exact = LOCALES.find((entry) => entry.code.toLowerCase() === tag.toLowerCase())
  if (exact?.enabled) return exact.code
  const wanted = maximize(tag)
  if (!wanted) return null
  const match = locales.find((entry) => {
    const have = maximize(entry.code)
    return have?.language === wanted.language && have.script === wanted.script
  })
  return match?.code ?? null
}
