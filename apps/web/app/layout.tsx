import type { Metadata, Viewport } from 'next'
import { headers } from 'next/headers'

import { Providers } from '@/components/providers/providers'
import { queryKeys } from '@/lib/api/query-keys'
import { brandStyle } from '@/lib/branding'
import { loadBranding } from '@/lib/branding/server'
import { localeInfo } from '@/lib/i18n'
import { loadDictionary } from '@/lib/i18n/load'
import { requestLocale } from '@/lib/server-locale'
import { handOver, isDocumentRequest, requestClient, signedIn } from '@/lib/server/scope'

import { plexMono, plexSans, plexThai } from './fonts'
import './globals.css'

export async function generateMetadata(): Promise<Metadata> {
  const branding = await loadBranding()
  const { name } = branding
  return {
    title: { default: name, template: `%s · ${name}` },
    description: (await loadDictionary(await requestLocale(), name)).meta.tagline,
    applicationName: name,
    ...(branding.icon_url ? { icons: { icon: branding.icon_url } } : {}),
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
  const branding = await loadBranding()
  const dict = await loadDictionary(locale, branding.name)
  const colors = brandStyle(branding)
  // Who is signed in is known to every component from the first drawing on, as the language above already depends on it.
  // Only a page that is being loaded needs it: afterwards the browser has it.
  const session = (await isDocumentRequest()) && (await signedIn()).me ? handOver(requestClient(), [queryKeys.me]) : undefined
  // Set by proxy.ts; inline scripts without it are refused by the Content-Security-Policy.
  const nonce = (await headers()).get('x-nonce') ?? undefined
  return (
    <html lang={locale} dir={localeInfo(locale).dir} suppressHydrationWarning className={`${plexThai.variable} ${plexSans.variable} ${plexMono.variable}`}>
      <body>
        {/* Holds only two colours checked to be #RRGGBB. */}
        {colors ? <style>{colors}</style> : null}
        <Providers initialLocale={locale} initialDict={dict} nonce={nonce} branding={branding} session={session}>
          {children}
        </Providers>
      </body>
    </html>
  )
}
