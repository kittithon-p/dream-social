import type { Metadata } from 'next'

import { NoticesView } from '@/components/notifications/notices-view'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('notifications')
}

export default function Page() {
  return <NoticesView />
}
