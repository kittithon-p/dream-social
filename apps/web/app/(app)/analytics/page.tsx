import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Analytics' }

export default function Page() {
  return <PhasePlaceholder navKey="analytics" contentKey="analytics" />
}
