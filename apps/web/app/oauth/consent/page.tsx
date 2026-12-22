import type { Metadata } from 'next'
import { Suspense } from 'react'

import { ConsentView } from '@/components/oauth/consent-view'

export const metadata: Metadata = { title: 'Authorize application', robots: { index: false }, referrer: 'no-referrer' }

export default function Page() {
  return (
    <main className="mx-auto min-h-dvh w-full max-w-lg px-4 py-10">
      <div className="rounded-lg border border-border bg-card p-6">
        <Suspense>
          <ConsentView />
        </Suspense>
      </div>
    </main>
  )
}
