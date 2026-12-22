import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { DashboardView } from '@/components/dashboard/dashboard-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('dashboard')
}

export default function Page() {
  return <DashboardView />
}
