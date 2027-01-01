import type { Metadata } from 'next'
import { Suspense } from 'react'

import { LanguageSwitch } from '@/components/common/language-switch'
import { ConsentView } from '@/components/oauth/consent-view'
import { pageTitle } from '@/lib/server-locale'
import { SignedInPrefetched } from '@/components/app/prefetched'
import { consentQuery } from '@/lib/api/queries'
import { authorizeParams } from '@/lib/pages/consent'
import { param, type Search } from '@/lib/server/pages'

export async function generateMetadata(): Promise<Metadata> {
  return { ...(await pageTitle('consent')), robots: { index: false }, referrer: 'no-referrer' }
}

export default async function Page({ searchParams }: { searchParams: Promise<Search> }) {
  const search = await searchParams
  const params = authorizeParams({ get: (name) => param(search, name) ?? null })
  return (
    <main className="mx-auto min-h-dvh w-full max-w-lg px-4 py-10">
      <div className="mb-4 flex justify-end">
        <LanguageSwitch />
      </div>
      <div className="rounded-lg border border-border bg-card p-6">
        <SignedInPrefetched queries={[consentQuery(params)]}>
          <Suspense>
            <ConsentView />
          </Suspense>
        </SignedInPrefetched>
      </div>
    </main>
  )
}
