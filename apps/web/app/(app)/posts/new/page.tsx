import type { Metadata } from 'next'
import { Suspense } from 'react'

import { navTitle } from '@/lib/server-locale'
import { PerWorkspace } from '@/components/app/per-workspace'
import { LoadingState } from '@/components/common/states'
import { ComposerPage } from '@/components/composer/composer-form'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('createPost')
}

export default function Page() {
  return (
    <Suspense fallback={<LoadingState rows={8} />}>
      <PerWorkspace>
        <ComposerPage />
      </PerWorkspace>
    </Suspense>
  )
}
