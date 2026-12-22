import type { Metadata, Viewport } from 'next'

import { Providers } from '@/components/providers/providers'
import { getDictionary } from '@/lib/i18n'
import { requestLocale } from '@/lib/server-locale'

import { plexMono, plexSans, plexThai } from './fonts'
import './globals.css'

export async function generateMetadata(): Promise<Metadata> {
  return {
    title: { default: 'Dream Social', template: '%s · Dream Social' },
    description: getDictionary(await requestLocale()).meta.tagline,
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
  return (
    <html lang={locale} suppressHydrationWarning className={`${plexThai.variable} ${plexSans.variable} ${plexMono.variable}`}>
      <body>
        <Providers initialLocale={locale}>{children}</Providers>
      </body>
    </html>
  )
}
