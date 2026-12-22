import type { Metadata } from 'next'
import { Suspense } from 'react'

import { LoadingState } from '@/components/common/states'
import { ComposerPage } from '@/components/composer/composer-form'

export const metadata: Metadata = { title: 'Create post' }

export default function Page() {
  return (
    <Suspense fallback={<LoadingState rows={8} />}>
      <ComposerPage />
    </Suspense>
  )
}
