'use client'

import { useQuery } from '@tanstack/react-query'
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'

import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { format, getDictionary, resolveLocale, type AppLocale, type Dictionary } from '@/lib/i18n'
import { LOCALE_COOKIE } from '@/lib/locale'

interface I18nContextValue {
  locale: AppLocale
  dict: Dictionary
  t: typeof format
  /** Overrides the locale for signed-out pages (signed-in users follow user.locale). */
  setGuestLocale: (locale: AppLocale) => void
}

const I18nContext = createContext<I18nContextValue | null>(null)

/**
 * Locale source of truth: the signed-in user's `locale` from the cached GET /me response.
 * The query is read-only here (enabled: false); the auth guard performs the actual fetch.
 */
export function I18nProvider({ children, initialLocale }: { children: React.ReactNode; initialLocale: AppLocale }) {
  const { data: me } = useQuery({ queryKey: queryKeys.me, queryFn: api.me.get, enabled: false })
  const [guestLocale, setGuestLocaleState] = useState<AppLocale | null>(null)
  const locale = resolveLocale(me?.user.locale ?? guestLocale ?? initialLocale)

  useEffect(() => {
    document.documentElement.lang = locale
  }, [locale])

  const setGuestLocale = useCallback((next: AppLocale) => {
    // Remembered so the server renders the next page in the same language.
    document.cookie = `${LOCALE_COOKIE}=${next}; Path=/; Max-Age=31536000; SameSite=Lax`
    setGuestLocaleState(next)
  }, [])
  const value = useMemo<I18nContextValue>(
    () => ({ locale, dict: getDictionary(locale), t: format, setGuestLocale }),
    [locale, setGuestLocale],
  )
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18nContextValue {
  const value = useContext(I18nContext)
  if (!value) throw new Error('useI18n must be used inside <I18nProvider>')
  return value
}
