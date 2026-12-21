import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Integrations' }

export default function Page() {
  return <PhasePlaceholder navKey="integrations" contentKey="integrations" />
}
