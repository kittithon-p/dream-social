import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { QueueView } from '@/components/queue/queue-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('queue')
}

export default function Page() {
  return <QueueView />
}
