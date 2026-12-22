import type { Metadata } from 'next'
import { Suspense } from 'react'

import { ResetPasswordForm } from '@/components/auth/reset-password-form'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { localizedTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return localizedTitle('ตั้งรหัสผ่านใหม่', 'Set a new password')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <ResetPasswordForm />
    </Suspense>
  )
}
