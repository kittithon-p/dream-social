import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Automation' }

export default function Page() {
  return <PhasePlaceholder navKey="automation" contentKey="automation" />
}
