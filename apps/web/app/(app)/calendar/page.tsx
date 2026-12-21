import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Calendar' }

export default function Page() {
  return <PhasePlaceholder navKey="calendar" contentKey="calendar" />
}
