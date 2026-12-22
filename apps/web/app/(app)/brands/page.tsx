import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { BrandsList } from '@/components/brands/brands-list'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('brands')
}

export default function Page() {
  return <BrandsList />
}
