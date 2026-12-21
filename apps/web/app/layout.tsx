import type { Metadata, Viewport } from 'next'

import { Providers } from '@/components/providers/providers'

import { plexMono, plexSans, plexThai } from './fonts'
import './globals.css'

export const metadata: Metadata = {
  title: { default: 'Dream Social', template: '%s · Dream Social' },
  description: 'ระบบจัดการโซเชียลมีเดียของ SunnyBooks',
  applicationName: 'Dream Social',
  robots: { index: false, follow: false },
}

export const viewport: Viewport = {
  themeColor: [
    { media: '(prefers-color-scheme: light)', color: '#F8FAFC' },
    { media: '(prefers-color-scheme: dark)', color: '#13172A' },
  ],
}

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="th" suppressHydrationWarning className={`${plexThai.variable} ${plexSans.variable} ${plexMono.variable}`}>
      <body>
        <Providers>{children}</Providers>
      </body>
    </html>
  )
}
