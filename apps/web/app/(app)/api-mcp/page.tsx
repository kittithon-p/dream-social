import type { Metadata } from 'next'

import { PerWorkspace } from '@/components/app/per-workspace'
import { navTitle } from '@/lib/server-locale'
import { ApiKeysView } from '@/components/api-keys/api-keys-view'
import { Prefetched } from '@/components/app/prefetched'
import { apiKeysQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('apiMcp')
}

export default function Page() {
  return (
    <Prefetched queries={apiKeysQueries}>
      <PerWorkspace>
        <ApiKeysView />
      </PerWorkspace>
    </Prefetched>
  )
}
