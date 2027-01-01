import type { Metadata } from 'next'
import { PublicPrefetched } from '@/components/app/prefetched'
import { authConfigQuery } from '@/lib/api/queries'

import { RegisterForm } from '@/components/auth/register-form'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('register')
}

export default function Page() {
  return (
    <PublicPrefetched queries={[authConfigQuery()]}>
      <RegisterForm />
    </PublicPrefetched>
  )
}
