import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Queue' }

export default function Page() {
  return <PhasePlaceholder navKey="queue" contentKey="queue" />
}
