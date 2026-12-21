import type { Metadata } from 'next'
import { Suspense } from 'react'

import { LoadingState } from '@/components/common/states'
import { SettingsView } from '@/components/settings/settings-view'

export const metadata: Metadata = { title: 'Settings' }

export default function Page() {
  return (
    <Suspense fallback={<LoadingState />}>
      <SettingsView />
    </Suspense>
  )
}
