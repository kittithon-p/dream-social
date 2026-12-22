import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { ApprovalsView } from '@/components/approvals/approvals-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('approvals')
}

export default function Page() {
  return <ApprovalsView />
}
