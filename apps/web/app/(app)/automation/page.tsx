import type { Metadata } from 'next'

import { AutomationView } from '@/components/automation/automation-view'
import { navTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('automation')
}

export default function Page() {
  return <AutomationView />
}
