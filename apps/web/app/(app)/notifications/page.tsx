import type { Metadata } from 'next'

import { NoticesView } from '@/components/notifications/notices-view'
import { pageTitle } from '@/lib/server-locale'
import { Prefetched } from '@/components/app/prefetched'
import { notificationsPageQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('notifications')
}

export default function Page() {
  return (
    <Prefetched queries={notificationsPageQueries}>
      <NoticesView />
    </Prefetched>
  )
}
