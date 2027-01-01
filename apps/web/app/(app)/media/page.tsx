import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { PerWorkspace } from '@/components/app/per-workspace'
import { MediaLibrary } from '@/components/media/media-library'
import { Prefetched } from '@/components/app/prefetched'
import { mediaQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('media')
}

export default function Page() {
  return (
    <Prefetched queries={mediaQueries}>
      <PerWorkspace>
        <MediaLibrary />
      </PerWorkspace>
    </Prefetched>
  )
}
