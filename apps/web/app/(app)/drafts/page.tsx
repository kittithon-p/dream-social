import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Drafts' }

export default function Page() {
  return <PhasePlaceholder navKey="drafts" contentKey="drafts" />
}
