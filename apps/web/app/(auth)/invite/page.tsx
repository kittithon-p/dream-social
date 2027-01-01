import type { Metadata } from 'next'

import { InviteAccept } from '@/components/auth/invite-accept'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('invite')
}

export default function Page() {
  return <InviteAccept />
}
