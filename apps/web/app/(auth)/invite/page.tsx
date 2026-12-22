import type { Metadata } from 'next'
import { Suspense } from 'react'

import { InviteAccept } from '@/components/auth/invite-accept'
import { AuthFallback } from '@/components/auth/auth-fallback'
import { localizedTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return localizedTitle('คำเชิญ', 'Invitation')
}

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <InviteAccept />
    </Suspense>
  )
}
