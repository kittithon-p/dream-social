import type { Metadata } from 'next'

import { AiView } from '@/components/ai/ai-view'
import { navTitle } from '@/lib/server-locale'
import { Prefetched } from '@/components/app/prefetched'
import { aiQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('ai')
}

export default function Page() {
  return (
    <Prefetched queries={aiQueries}>
      <AiView />
    </Prefetched>
  )
}
