import type { Metadata } from 'next'
import { Suspense } from 'react'

import { navTitle } from '@/lib/server-locale'
import { LoadingState } from '@/components/common/states'
import { TeamView } from '@/components/team/team-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('team')
}

export default function Page() {
  return (
    <Suspense fallback={<LoadingState />}>
      <TeamView />
    </Suspense>
  )
}
