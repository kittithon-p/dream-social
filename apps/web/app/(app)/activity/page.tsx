import type { Metadata } from 'next'
import { Suspense } from 'react'

import { navTitle } from '@/lib/server-locale'
import { ActivityView } from '@/components/activity/activity-view'
import { LoadingState } from '@/components/common/states'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('activity')
}

export default function Page() {
  return (
    <Suspense fallback={<LoadingState />}>
      <ActivityView />
    </Suspense>
  )
}
