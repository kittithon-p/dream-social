import type { Metadata } from 'next'
import { cookies, headers } from 'next/headers'

import type { AppLocale } from '@/lib/i18n'
import { LOCALE_COOKIE, pickLocale } from '@/lib/locale'

export async function requestLocale(): Promise<AppLocale> {
  const [cookieStore, headerStore] = await Promise.all([cookies(), headers()])
  return pickLocale(cookieStore.get(LOCALE_COOKIE)?.value, headerStore.get('accept-language'))
}

export async function localizedTitle(th: string, en: string): Promise<Metadata> {
  return { title: (await requestLocale()) === 'th' ? th : en }
}
