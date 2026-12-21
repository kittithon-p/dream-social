import type { Metadata } from 'next'
import { Suspense } from 'react'

import { LoadingState } from '@/components/common/states'
import { TeamView } from '@/components/team/team-view'

export const metadata: Metadata = { title: 'Team' }

export default function Page() {
  return (
    <Suspense fallback={<LoadingState />}>
      <TeamView />
    </Suspense>
  )
}
