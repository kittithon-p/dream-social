import type { Metadata } from 'next'
import { Suspense } from 'react'

import { AuthFallback } from '@/components/auth/auth-fallback'
import { VerifyRegistration } from '@/components/auth/verify-registration'
import { pageTitle } from '@/lib/server-locale'

export async function generateMetadata(): Promise<Metadata> {
  // The address carries a one-time token: never send it on as a referrer.
  return { ...(await pageTitle('verifyRegistration')), referrer: 'no-referrer' }
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <VerifyRegistration />
    </Suspense>
  )
}
