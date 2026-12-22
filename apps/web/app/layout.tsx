import type { Metadata, Viewport } from 'next'
import { headers } from 'next/headers'

import { Providers } from '@/components/providers/providers'
import { localeInfo } from '@/lib/i18n'
import { loadDictionary } from '@/lib/i18n/load'
import { requestLocale } from '@/lib/server-locale'

import { plexMono, plexSans, plexThai } from './fonts'
import './globals.css'

export async function generateMetadata(): Promise<Metadata> {
  return {
    title: { default: 'Dream Social', template: '%s · Dream Social' },
    description: (await loadDictionary(await requestLocale())).meta.tagline,
    applicationName: 'Dream Social',
    robots: { index: false, follow: false },
  }
}

export const viewport: Viewport = {
  themeColor: [
    { media: '(prefers-color-scheme: light)', color: '#F8FAFC' },
    { media: '(prefers-color-scheme: dark)', color: '#13172A' },
  ],
}

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const locale = await requestLocale()
  const dict = await loadDictionary(locale)
  // Set by proxy.ts; inline scripts without it are refused by the Content-Security-Policy.
  const nonce = (await headers()).get('x-nonce') ?? undefined
  return (
    <html lang={locale} dir={localeInfo(locale).dir} suppressHydrationWarning className={`${plexThai.variable} ${plexSans.variable} ${plexMono.variable}`}>
      <body>
        <Providers initialLocale={locale} initialDict={dict} nonce={nonce}>
          {children}
        </Providers>
      </body>
    </html>
  )
}
