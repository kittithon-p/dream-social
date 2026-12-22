import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { SocialAccountsView } from '@/components/social/social-accounts-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('socialAccounts')
}

export default function Page() {
  return <SocialAccountsView />
}
