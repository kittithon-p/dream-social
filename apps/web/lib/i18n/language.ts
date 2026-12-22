import type { AppLocale } from '@/lib/i18n'

import { localeInfo } from './registry'

/** Suggestions for a brand's content language; any well-formed BCP 47 tag is accepted. */
export const CONTENT_LANGUAGES = ['en', 'th', 'zh-Hans', 'zh-Hant', 'es', 'es-MX', 'pt-BR', 'fr', 'de', 'ja', 'ko', 'id', 'vi', 'ar', 'hi', 'ru', 'it', 'nl', 'pl', 'tr', 'ms', 'fil'] as const

export function isLanguageTag(tag: string): boolean {
  try {
    return Intl.getCanonicalLocales(tag).length === 1
  } catch {
    return false
  }
}

/** A content language named in the interface language. */
export function languageName(tag: string, locale: AppLocale): string {
  if (!isLanguageTag(tag)) return tag
  return new Intl.DisplayNames([localeInfo(locale).intl], { type: 'language' }).of(tag) ?? tag
}
