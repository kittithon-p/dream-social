import type { Metadata } from 'next'

import { MfaForm } from '@/components/auth/mfa-form'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('mfa')
}

export default function Page() {
  return <MfaForm />
}
