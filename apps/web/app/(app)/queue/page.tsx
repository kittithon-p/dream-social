import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { QueueView } from '@/components/queue/queue-view'
import { Prefetched } from '@/components/app/prefetched'
import { queueQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('queue')
}

export default function Page() {
  return (
    <Prefetched queries={queueQueries}>
      <QueueView />
    </Prefetched>
  )
}
