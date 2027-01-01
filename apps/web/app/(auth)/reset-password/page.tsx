import type { Metadata } from 'next'

import { ResetPasswordForm } from '@/components/auth/reset-password-form'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('resetPassword')
}

export default function Page() {
  return <ResetPasswordForm />
}
