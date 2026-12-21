import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Campaigns' }

export default function Page() {
  return <PhasePlaceholder navKey="campaigns" contentKey="campaigns" />
}
