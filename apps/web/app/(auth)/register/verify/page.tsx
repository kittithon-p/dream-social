import type { Metadata } from 'next'

import { VerifyRegistration } from '@/components/auth/verify-registration'
import { pageTitle } from '@/lib/server-locale'

export async function generateMetadata(): Promise<Metadata> {
  return pageTitle('verifyRegistration')
}

export default function Page() {
  return <VerifyRegistration />
}
