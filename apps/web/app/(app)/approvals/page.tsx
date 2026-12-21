import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Approvals' }

export default function Page() {
  return <PhasePlaceholder navKey="approvals" contentKey="approvals" />
}
