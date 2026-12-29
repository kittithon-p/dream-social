import type { Metadata } from 'next'

import { PerWorkspace } from '@/components/app/per-workspace'
import { AutomationView } from '@/components/automation/automation-view'
import { navTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('automation')
}

export default function Page() {
  return (
    <PerWorkspace>
      <AutomationView />
    </PerWorkspace>
  )
}
