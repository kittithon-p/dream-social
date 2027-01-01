import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { ActivityView } from '@/components/activity/activity-view'
import { Prefetched } from '@/components/app/prefetched'
import { activityQueries, type Search } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('activity')
}

export default async function Page({ searchParams }: { searchParams: Promise<Search> }) {
  const search = await searchParams
  return (
    <Prefetched queries={(scope) => activityQueries(scope, search)}>
      <ActivityView />
    </Prefetched>
  )
}
