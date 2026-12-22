'use client'

import { useState } from 'react'

import { LOCALE_COOKIE, pickLocale } from '@/lib/locale'

const TEXT = {
  th: { title: 'เกิดข้อผิดพลาดที่ไม่คาดคิด', retry: 'ลองอีกครั้ง' },
  en: { title: 'Something unexpected happened', retry: 'Try again' },
}

/** Replaces the root layout, so it cannot use the providers and picks its language from the browser. */
export default function GlobalError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const [locale] = useState(() => {
    if (typeof document === 'undefined') return 'en' as const
    const cookie = new RegExp(`(?:^|; )${LOCALE_COOKIE}=([^;]*)`).exec(document.cookie)?.[1]
    return pickLocale(cookie, navigator.languages.join(','))
  })
  const text = TEXT[locale]
  return (
    <html lang={locale}>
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
