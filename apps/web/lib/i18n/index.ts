import { en } from './en'
import { th } from './th'
import type { Dictionary } from './types'

export type { Dictionary }
export type AppLocale = 'th' | 'en'

export const DEFAULT_LOCALE: AppLocale = 'th'
export const dictionaries: Record<AppLocale, Dictionary> = { th, en }

export function resolveLocale(value: string | null | undefined): AppLocale {
  return value === 'en' || value === 'th' ? value : DEFAULT_LOCALE
}

export function getDictionary(locale: string | null | undefined): Dictionary {
  return dictionaries[resolveLocale(locale)]
}

/** BCP 47 tag used for Intl formatting. Thai uses the Gregorian calendar for unambiguous dates. */
export function intlLocale(locale: AppLocale): string {
  return locale === 'th' ? 'th-TH-u-ca-buddhist' : 'en-GB'
}

/** Replaces `{name}` placeholders. Unknown placeholders are left untouched. */
export function format(template: string, values: Record<string, string | number> = {}): string {
  return template.replace(/\{(\w+)\}/g, (match, key: string) => {
    const value = values[key]
    return value === undefined ? match : String(value)
  })
}
