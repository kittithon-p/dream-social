import type { Metadata } from 'next'
import { PublicPrefetched } from '@/components/app/prefetched'
import { authConfigQuery } from '@/lib/api/queries'

import { LoginForm } from '@/components/auth/login-form'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('login')
}

export default function Page() {
  return (
    <PublicPrefetched queries={[authConfigQuery()]}>
      <LoginForm />
    </PublicPrefetched>
  )
}
