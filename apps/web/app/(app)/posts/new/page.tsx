import type { Metadata } from 'next'
import { Suspense } from 'react'

import { navTitle } from '@/lib/server-locale'
import { PerWorkspace } from '@/components/app/per-workspace'
import { LoadingState } from '@/components/common/states'
import { ComposerPage } from '@/components/composer/composer-form'
import { Prefetched } from '@/components/app/prefetched'
import { composerQueries, type Search } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('createPost')
}

export default async function Page({ searchParams }: { searchParams: Promise<Search> }) {
  const search = await searchParams
  return (
    <Prefetched queries={(scope) => composerQueries(scope, search)}>
      <Suspense fallback={<LoadingState rows={8} />}>
        <PerWorkspace>
          <ComposerPage />
        </PerWorkspace>
      </Suspense>
    </Prefetched>
  )
}
