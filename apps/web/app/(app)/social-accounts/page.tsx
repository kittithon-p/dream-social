import type { Metadata } from 'next'

import { SocialAccountsView } from '@/components/social/social-accounts-view'

export const metadata: Metadata = { title: 'Social accounts' }

export default function Page() {
  return <SocialAccountsView />
}
