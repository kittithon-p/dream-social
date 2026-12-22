import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { IntegrationsView } from '@/components/integrations/integrations-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('integrations')
}

export default function Page() {
  return <IntegrationsView />
}
