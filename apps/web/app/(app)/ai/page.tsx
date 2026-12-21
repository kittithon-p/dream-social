import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'AI Assistant' }

export default function Page() {
  return <PhasePlaceholder navKey="ai" contentKey="ai" />
}
