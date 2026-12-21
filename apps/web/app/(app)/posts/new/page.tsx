import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Create Post' }

export default function Page() {
  return <PhasePlaceholder navKey="createPost" contentKey="createPost" />
}
