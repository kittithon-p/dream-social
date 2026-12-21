import type { Metadata } from 'next'

import { BrandDetail } from '@/components/brands/brand-detail'

export const metadata: Metadata = { title: 'Brand' }

export default async function Page({ params }: PageProps<'/brands/[brandId]'>) {
  const { brandId } = await params
  return <BrandDetail brandId={brandId} />
}
