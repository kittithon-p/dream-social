import type { Metadata } from 'next'

import { PerWorkspace } from '@/components/app/per-workspace'
import { navTitle } from '@/lib/server-locale'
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
      <PerWorkspace>
        <TeamView />
      </PerWorkspace>
    </Prefetched>
  )
}
