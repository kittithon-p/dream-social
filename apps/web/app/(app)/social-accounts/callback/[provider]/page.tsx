import type { Metadata } from 'next'
import { Suspense } from 'react'

import { CallbackView } from '@/components/social/callback-view'

export const metadata: Metadata = { title: 'Connect account' }

export default function Page() {
  return (
    <Suspense>
      <CallbackView />
    </Suspense>
  )
}
