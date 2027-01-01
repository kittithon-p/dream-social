import type { Metadata } from 'next'
import { cookies, headers } from 'next/headers'

import { isLocaleCode, type AppLocale, type Dictionary } from '@/lib/i18n'
import { loadDictionary } from '@/lib/i18n/load'
import { LOCALE_COOKIE, pickLocale } from '@/lib/locale'
import { isDocumentRequest, signedIn } from '@/lib/server/scope'

/**
 * The language of the person signed in, else the one chosen before signing in, else the browser's. A fetch of the router
 * takes it from the cookie, where the browser keeps the person's language (components/providers/i18n-provider.tsx).
 */
export async function requestLocale(): Promise<AppLocale> {
  const preferred = (await isDocumentRequest()) ? (await signedIn()).me?.user.locale : undefined
  if (isLocaleCode(preferred)) return preferred
  const [cookieStore, headerStore] = await Promise.all([cookies(), headers()])
  return pickLocale(cookieStore.get(LOCALE_COOKIE)?.value, headerStore.get('accept-language'))
}

export async function pageTitle(key: keyof Dictionary['pageTitles']): Promise<Metadata> {
  return { title: (await loadDictionary(await requestLocale())).pageTitles[key] }
}

export async function navTitle(key: keyof Dictionary['nav']['items']): Promise<Metadata> {
  return { title: (await loadDictionary(await requestLocale())).nav.items[key] }
}
