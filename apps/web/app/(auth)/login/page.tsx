import type { Metadata } from 'next'
import { Suspense } from 'react'

import { LoginForm } from '@/components/auth/login-form'
import { AuthFallback } from '@/components/auth/auth-fallback'

export const metadata: Metadata = { title: 'เข้าสู่ระบบ' }

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <LoginForm />
    </Suspense>
  )
}
