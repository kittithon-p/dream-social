import type { Metadata } from 'next'

import { pageTitle } from '@/lib/server-locale'
import { BrandDetail } from '@/components/brands/brand-detail'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('brand')
}

export default async function Page({ params }: PageProps<'/brands/[brandId]'>) {
  const { brandId } = await params
  return <BrandDetail brandId={brandId} />
}
