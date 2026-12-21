import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Failed Posts' }

export default function Page() {
  return <PhasePlaceholder navKey="failed" contentKey="failed" />
}
