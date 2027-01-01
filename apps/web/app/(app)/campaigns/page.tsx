import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { CampaignsView } from '@/components/campaigns/campaigns-view'
import { Prefetched } from '@/components/app/prefetched'
import { campaignsQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('campaigns')
}

export default function Page() {
  return (
    <Prefetched queries={campaignsQueries}>
      <CampaignsView />
    </Prefetched>
  )
}
