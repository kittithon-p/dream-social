import type { Metadata } from 'next'
import { Suspense } from 'react'

import { InviteAccept } from '@/components/auth/invite-accept'
import { AuthFallback } from '@/components/auth/auth-fallback'

export const metadata: Metadata = { title: 'คำเชิญ' }

export default function Page() {
  return (
    <Suspense fallback={<AuthFallback />}>
      <InviteAccept />
    </Suspense>
  )
}
