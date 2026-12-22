import type { Metadata } from 'next'
import { Suspense } from 'react'

import { ForgotPasswordForm } from '@/components/auth/forgot-password-form'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { localizedTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return localizedTitle('ลืมรหัสผ่าน', 'Forgot password')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <ForgotPasswordForm />
    </Suspense>
  )
}
