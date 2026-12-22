'use client'

import { useEffect, useState } from 'react'

import { localeInfo, type Dictionary } from '@/lib/i18n'
import { loadDictionary } from '@/lib/i18n/load'
import { LOCALE_COOKIE, pickLocale } from '@/lib/locale'

/** Replaces the root layout, so it cannot use the providers: it loads the browser's language itself. */
export default function GlobalError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const [state, setState] = useState<{ locale: string; dict: Dictionary | null }>({ locale: 'en', dict: null })
  useEffect(() => {
    const cookie = new RegExp(`(?:^|; )${LOCALE_COOKIE}=([^;]*)`).exec(document.cookie)?.[1]
    const locale = pickLocale(cookie, navigator.languages.join(','))
    void loadDictionary(locale).then((dict) => setState({ locale, dict }))
  }, [])
  const locale = state.locale
  const text = { title: state.dict?.errorPage.title ?? 'Something unexpected happened', retry: state.dict?.common.retry ?? 'Try again' }
  return (
    <html lang={locale} dir={localeInfo(locale).dir}>
      <body style={{ fontFamily: 'system-ui, sans-serif', padding: '3rem 1.5rem', maxWidth: 520, margin: '0 auto', lineHeight: 1.7 }}>
        <h1 style={{ fontSize: '1.5rem' }}>{text.title}</h1>
        {error.digest ? <p style={{ fontFamily: 'monospace', fontSize: 12 }}>Ref: {error.digest}</p> : null}
        <button type="button" onClick={reset} style={{ marginTop: 16, padding: '8px 16px' }}>
          {text.retry}
        </button>
      </body>
    </html>
  )
}
