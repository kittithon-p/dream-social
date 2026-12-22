import type { Metadata } from 'next'

import { AiView } from '@/components/ai/ai-view'
import { navTitle } from '@/lib/server-locale'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('ai')
}

export default function Page() {
  return <AiView />
}
