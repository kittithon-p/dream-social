import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { CampaignsView } from '@/components/campaigns/campaigns-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('campaigns')
}

export default function Page() {
  return <CampaignsView />
}
