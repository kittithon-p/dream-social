import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { PerWorkspace } from '@/components/app/per-workspace'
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
      <PerWorkspace>
        <ComposerPage />
      </PerWorkspace>
    </Prefetched>
  )
}
