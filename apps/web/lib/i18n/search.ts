import type { AppLocale } from '@/lib/i18n'

import { localeInfo, type LocaleInfo } from './registry'

/** Matches a language by its own name, its code, or its name in the current interface language. */
export function searchLocales(locales: readonly LocaleInfo[], query: string, current: AppLocale): LocaleInfo[] {
  const needle = query.trim().toLocaleLowerCase()
  if (!needle) return [...locales]
  const names = new Intl.DisplayNames([localeInfo(current).intl], { type: 'language' })
  return locales.filter((entry) => {
    const translated = entry.code.includes('X') ? '' : (names.of(entry.code) ?? '')
    return [entry.name, entry.code, translated].some((text) => text.toLocaleLowerCase().includes(needle))
  })
}
