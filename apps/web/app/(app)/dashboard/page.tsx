import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { DashboardView } from '@/components/dashboard/dashboard-view'
import { Prefetched } from '@/components/app/prefetched'
import { dashboardQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('dashboard')
}

export default function Page() {
  return (
    <Prefetched queries={dashboardQueries}>
      <DashboardView />
    </Prefetched>
  )
}
