import type { Metadata } from 'next'
import { Suspense } from 'react'

import { pageTitle } from '@/lib/server-locale'
import { CallbackView } from '@/components/social/callback-view'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('connectAccount')
}

export default function Page() {
  return (
    <Suspense>
      <CallbackView />
    </Suspense>
  )
}
