import type { Metadata } from 'next'
import { Suspense } from 'react'

import { RegisterForm } from '@/components/auth/register-form'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { localizedTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return localizedTitle('สมัครใช้งาน', 'Register')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <RegisterForm />
    </Suspense>
  )
}
