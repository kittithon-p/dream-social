import type { Metadata } from 'next'
import { Suspense } from 'react'

import { LoginForm } from '@/components/auth/login-form'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('login')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <LoginForm />
    </Suspense>
  )
}
