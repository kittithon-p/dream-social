import type { Metadata } from 'next'

import { pageTitle } from '@/lib/server-locale'
import { NewBrand } from '@/components/brands/brand-detail'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('newBrand')
}

export default function Page() {
  return <NewBrand />
}
