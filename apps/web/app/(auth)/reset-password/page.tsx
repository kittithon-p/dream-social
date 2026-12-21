import type { Metadata } from 'next'
import { Suspense } from 'react'

import { ResetPasswordForm } from '@/components/auth/reset-password-form'
import { AuthFallback } from '@/components/auth/auth-fallback'

export const metadata: Metadata = { title: 'ตั้งรหัสผ่านใหม่' }

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <ResetPasswordForm />
    </Suspense>
  )
}
