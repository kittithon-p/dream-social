import type { Metadata } from 'next'
import { Suspense } from 'react'

import { MfaForm } from '@/components/auth/mfa-form'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { localizedTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return localizedTitle('ยืนยันตัวตนสองขั้นตอน', 'Two-factor verification')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <MfaForm />
    </Suspense>
  )
}
