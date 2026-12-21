import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Published' }

export default function Page() {
  return <PhasePlaceholder navKey="published" contentKey="published" />
}
