import type { Metadata } from 'next'

import { PerWorkspace } from '@/components/app/per-workspace'
import { navTitle } from '@/lib/server-locale'
import { SocialAccountsView } from '@/components/social/social-accounts-view'
import { Prefetched } from '@/components/app/prefetched'
import { socialAccountsQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('socialAccounts')
}

export default function Page() {
  return (
    <Prefetched queries={socialAccountsQueries}>
      <PerWorkspace>
        <SocialAccountsView />
      </PerWorkspace>
    </Prefetched>
  )
}
