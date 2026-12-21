import type { Metadata } from 'next'
import { Suspense } from 'react'

import { ForgotPasswordForm } from '@/components/auth/forgot-password-form'
import { AuthFallback } from '@/components/auth/auth-fallback'

export const metadata: Metadata = { title: 'ลืมรหัสผ่าน' }

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <ForgotPasswordForm />
    </Suspense>
  )
}
