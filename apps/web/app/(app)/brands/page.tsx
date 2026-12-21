import type { Metadata } from 'next'

import { BrandsList } from '@/components/brands/brands-list'

export const metadata: Metadata = { title: 'Brands' }

export default function Page() {
  return <BrandsList />
}
