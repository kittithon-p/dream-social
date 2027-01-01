import type { Metadata } from 'next'

import { AnalyticsView } from '@/components/analytics/analytics-view'
import { navTitle } from '@/lib/server-locale'
import { Prefetched } from '@/components/app/prefetched'
import { analyticsQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('analytics')
}

export default function Page() {
  return (
    <Prefetched queries={analyticsQueries}>
      <AnalyticsView />
    </Prefetched>
  )
}
