import type { Metadata } from 'next'

import { pageTitle } from '@/lib/server-locale'
import { BrandDetail } from '@/components/brands/brand-detail'
import { Prefetched } from '@/components/app/prefetched'
import { brandQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('brand')
}

export default async function Page({ params }: PageProps<'/brands/[brandId]'>) {
  const { brandId } = await params
  return (
    <Prefetched queries={(scope) => brandQueries(scope, brandId)}>
      <BrandDetail brandId={brandId} />
    </Prefetched>
  )
}
