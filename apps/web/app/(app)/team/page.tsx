import type { Metadata } from 'next'
import { Suspense } from 'react'

import { navTitle } from '@/lib/server-locale'
import { LoadingState } from '@/components/common/states'
import { TeamView } from '@/components/team/team-view'
import { Prefetched } from '@/components/app/prefetched'
import { teamQueries, type Search } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('team')
}

export default async function Page({ searchParams }: { searchParams: Promise<Search> }) {
  const search = await searchParams
  return (
    <Prefetched queries={(scope) => teamQueries(scope, search)}>
      <Suspense fallback={<LoadingState />}>
        <TeamView />
      </Suspense>
    </Prefetched>
  )
}
