import type { Metadata } from 'next'

import { PerWorkspace } from '@/components/app/per-workspace'
import { navTitle } from '@/lib/server-locale'
import { IntegrationsView } from '@/components/integrations/integrations-view'
import { Prefetched } from '@/components/app/prefetched'
import { integrationsQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('integrations')
}

export default function Page() {
  return (
    <Prefetched queries={integrationsQueries}>
      <PerWorkspace>
        <IntegrationsView />
      </PerWorkspace>
    </Prefetched>
  )
}
