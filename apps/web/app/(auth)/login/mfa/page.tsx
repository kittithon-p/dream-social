import type { Metadata } from 'next'
import { Suspense } from 'react'

import { MfaForm } from '@/components/auth/mfa-form'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('mfa')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <MfaForm />
    </Suspense>
  )
}
