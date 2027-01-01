import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { ApprovalsView } from '@/components/approvals/approvals-view'
import { Prefetched } from '@/components/app/prefetched'
import { approvalsQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('approvals')
}

export default function Page() {
  return (
    <Prefetched queries={approvalsQueries}>
      <ApprovalsView />
    </Prefetched>
  )
}
