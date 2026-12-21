import type { Metadata } from 'next'
import { Suspense } from 'react'

import { RegisterForm } from '@/components/auth/register-form'
import { AuthFallback } from '@/components/auth/auth-fallback'

export const metadata: Metadata = { title: 'สมัครใช้งาน' }

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <RegisterForm />
    </Suspense>
  )
}
