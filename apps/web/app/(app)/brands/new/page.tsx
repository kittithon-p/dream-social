import type { Metadata } from 'next'

import { NewBrand } from '@/components/brands/brand-detail'

export const metadata: Metadata = { title: 'New brand' }

export default function Page() {
  return <NewBrand />
}
