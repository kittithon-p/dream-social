import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { ApiKeysView } from '@/components/api-keys/api-keys-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('apiMcp')
}

export default function Page() {
  return <ApiKeysView />
}
