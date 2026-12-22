import type { Metadata } from 'next'
import { Suspense } from 'react'

import { InviteAccept } from '@/components/auth/invite-accept'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('invite')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <InviteAccept />
    </Suspense>
  )
}
