import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('ai')
}

export default function Page() {
  return <PhasePlaceholder navKey="ai" contentKey="ai" />
}
