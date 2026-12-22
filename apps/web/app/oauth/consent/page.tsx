import type { Metadata } from 'next'
import { Suspense } from 'react'

import { LanguageSwitch } from '@/components/common/language-switch'
import { ConsentView } from '@/components/oauth/consent-view'
import { localizedTitle } from '@/lib/server-locale'

export async function generateMetadata(): Promise<Metadata> {
  return { ...(await localizedTitle('อนุญาตแอป', 'Authorize application')), robots: { index: false }, referrer: 'no-referrer' }
}

export default function Page() {
  return (
    <main className="mx-auto min-h-dvh w-full max-w-lg px-4 py-10">
      <div className="mb-4 flex justify-end">
        <LanguageSwitch />
      </div>
      <div className="rounded-lg border border-border bg-card p-6">
        <Suspense>
          <ConsentView />
        </Suspense>
      </div>
    </main>
  )
}
