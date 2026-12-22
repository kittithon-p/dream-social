'use client'

import { useQuery } from '@tanstack/react-query'
import { Direction } from 'radix-ui'
import { useRouter } from 'next/navigation'
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'

import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { format, isLocaleCode, localeInfo, type AppLocale, type Dictionary } from '@/lib/i18n'
import { loadDictionary } from '@/lib/i18n/load'
import type { MessageValues } from '@/lib/i18n/message'
import { LOCALE_COOKIE } from '@/lib/locale'

import { useBranding } from './branding-provider'

interface I18nContextValue {
  locale: AppLocale
  dir: 'ltr' | 'rtl'
  dict: Dictionary
  t: (template: string, values?: MessageValues) => string
  /** Chooses the language for signed-out pages and remembers it (signed-in users follow user.locale). */
  setGuestLocale: (locale: AppLocale) => void
}

const I18nContext = createContext<I18nContextValue | null>(null)

function remember(locale: AppLocale): void {
  // So the server renders the next page in the same language.
  document.cookie = `${LOCALE_COOKIE}=${locale}; Path=/; Max-Age=31536000; SameSite=Lax`
}

/**
 * The signed-in user's `locale` from the cached GET /me wins; the query is read-only here (the auth guard fetches
 * it). The server renders with its best guess and passes that dictionary in; others are loaded on demand.
 */
export function I18nProvider({ children, initialLocale, initialDict }: { children: React.ReactNode; initialLocale: AppLocale; initialDict: Dictionary }) {
  const { data: me } = useQuery({ queryKey: queryKeys.me, queryFn: api.me.get, enabled: false })
  const router = useRouter()
  const { name: appName } = useBranding()
  const [guest, setGuest] = useState<AppLocale | null>(null)
  const [loaded, setLoaded] = useState({ locale: initialLocale, dict: initialDict })
  const preferred = me?.user.locale
  const timeZone = me?.user.timezone || undefined
  const wanted = isLocaleCode(preferred) ? preferred : (guest ?? initialLocale)

  useEffect(() => {
    if (isLocaleCode(preferred)) remember(preferred)
  }, [preferred])

  useEffect(() => {
    if (wanted === loaded.locale) return
    let cancelled = false
    void loadDictionary(wanted, appName).then((dict) => {
      if (cancelled) return
      setLoaded({ locale: wanted, dict })
      remember(wanted)
      router.refresh() // server-rendered titles follow
    })
    return () => {
      cancelled = true
    }
  }, [wanted, loaded.locale, router, appName])

  const { locale, dict } = loaded
  const dir = localeInfo(locale).dir
  useEffect(() => {
    document.documentElement.lang = locale
    document.documentElement.dir = dir
  }, [locale, dir])

  const setGuestLocale = useCallback((next: AppLocale) => {
    remember(next)
    setGuest(next)
  }, [])
  const value = useMemo<I18nContextValue>(
    () => ({ locale, dir, dict, t: (template, values) => format(template, values, locale, timeZone), setGuestLocale }),
    [locale, dir, dict, timeZone, setGuestLocale],
  )
  return (
    <I18nContext.Provider value={value}>
      <Direction.Provider dir={dir}>{children}</Direction.Provider>
    </I18nContext.Provider>
  )
}

export function useI18n(): I18nContextValue {
  const value = useContext(I18nContext)
  if (!value) throw new Error('useI18n must be used inside <I18nProvider>')
  return value
}
