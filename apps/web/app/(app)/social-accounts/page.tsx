import type { Metadata } from 'next'

import { PhasePlaceholder } from '@/components/common/phase-placeholder'

export const metadata: Metadata = { title: 'Social Accounts' }

export default function Page() {
  return <PhasePlaceholder navKey="socialAccounts" contentKey="socialAccounts" />
}
