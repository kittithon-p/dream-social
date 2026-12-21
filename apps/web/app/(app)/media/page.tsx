import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Media Library' }

export default function Page() {
  return <PhasePlaceholder navKey="media" contentKey="media" />
}
