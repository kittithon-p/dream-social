import type { Metadata } from 'next'

import { AnalyticsView } from '@/components/analytics/analytics-view'
import { navTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('analytics')
}

export default function Page() {
  return <AnalyticsView />
}
