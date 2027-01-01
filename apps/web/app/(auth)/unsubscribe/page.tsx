import type { Metadata } from 'next'

import { UnsubscribeView } from '@/components/auth/unsubscribe-view'
import { pageTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('unsubscribe')
}

export default function Page() {
  return <UnsubscribeView />
}
