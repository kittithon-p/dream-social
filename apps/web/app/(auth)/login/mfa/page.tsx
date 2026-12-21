import type { Metadata } from 'next'
import { Suspense } from 'react'

import { MfaForm } from '@/components/auth/mfa-form'
import { AuthFallback } from '@/components/auth/auth-fallback'

export const metadata: Metadata = { title: 'ยืนยันตัวตนสองขั้นตอน' }

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <MfaForm />
    </Suspense>
  )
}
