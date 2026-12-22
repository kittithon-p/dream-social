import type { Metadata } from 'next'
import { Suspense } from 'react'

import { navTitle } from '@/lib/server-locale'
import { LoadingState } from '@/components/common/states'
import { SettingsView } from '@/components/settings/settings-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('settings')
}

export default function Page() {
  return (
    <Suspense fallback={<LoadingState />}>
      <SettingsView />
    </Suspense>
  )
}
