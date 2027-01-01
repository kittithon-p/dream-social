import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { SettingsView } from '@/components/settings/settings-view'
import { Prefetched } from '@/components/app/prefetched'
import { settingsQueries, type Search } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('settings')
}

export default async function Page({ searchParams }: { searchParams: Promise<Search> }) {
  const search = await searchParams
  return (
    <Prefetched queries={(scope) => settingsQueries(scope, search)}>
      <SettingsView />
    </Prefetched>
  )
}
