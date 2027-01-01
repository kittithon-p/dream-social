import type en from '@/i18n/messages/en.json'

import { formatMessage, type MessageValues } from './message'
import { localeInfo, SOURCE_LOCALE } from './registry'

/** Shape of every dictionary: the English file is the source and the fallback for missing text. */
export type Dictionary = typeof en
/** A code from i18n/registry.json. */
export type AppLocale = string

export const DEFAULT_LOCALE: AppLocale = SOURCE_LOCALE

export { isLocaleCode, localeInfo, LOCALES, matchLocale, pickerLocales, type LocaleInfo } from './registry'

export function resolveLocale(value: string | null | undefined): AppLocale {
  return localeInfo(value).code
}

/** BCP 47 tag for Intl display formatting. Never use it for machine values: its calendar may not be Gregorian. */
export function intlLocale(locale: AppLocale): string {
  return localeInfo(locale).intl
}

/** Formats a message; pass the dictionary's `meta.code` so plural rules match the text. */
export function format(template: string, values: MessageValues = {}, locale: AppLocale = DEFAULT_LOCALE, timeZone?: string): string {
  return formatMessage(template, values, intlLocale(locale), timeZone)
}

/** First day of the week for a language (0 = Sunday … 6 = Saturday). */
export function firstDayOfWeek(locale: AppLocale): number {
  // The engines disagree here, and the server draws the calendars the browser takes over: Node and Chromium start
  // a week in China on Monday, WebKit on Sunday.
  if (intlLocale(locale) === 'zh-Hans-CN') return 1
  const value = new Intl.Locale(intlLocale(locale)) as Intl.Locale & { getWeekInfo?: () => { firstDay: number }; weekInfo?: { firstDay: number } }
  const day = (value.getWeekInfo?.() ?? value.weekInfo)?.firstDay ?? 1
  return day % 7
}
