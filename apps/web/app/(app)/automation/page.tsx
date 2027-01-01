import type { Metadata } from 'next'

import { PerWorkspace } from '@/components/app/per-workspace'
import { AutomationView } from '@/components/automation/automation-view'
import { navTitle } from '@/lib/server-locale'
import { Prefetched } from '@/components/app/prefetched'
import { automationQueries, type Search } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('automation')
}

export default async function Page({ searchParams }: { searchParams: Promise<Search> }) {
  const search = await searchParams
  return (
    <Prefetched queries={(scope) => automationQueries(scope, search)}>
      <PerWorkspace>
        <AutomationView />
      </PerWorkspace>
    </Prefetched>
  )
}
