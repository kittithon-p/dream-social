import type { Metadata } from 'next'
import { Suspense } from 'react'

import { ActivityView } from '@/components/activity/activity-view'
import { LoadingState } from '@/components/common/states'

export const metadata: Metadata = { title: 'Activity Logs' }

export default function Page() {
  return (
    <Suspense fallback={<LoadingState />}>
      <ActivityView />
    </Suspense>
  )
}
